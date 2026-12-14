// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build cgo && darwin

package gui

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#import <AppKit/AppKit.h>
#include <stdlib.h>

static NSString *const kcFrameName = @"KooperConsole";

// kcSavedSize is the window's size as AppKit last saved it, made to fit
// the screen with the menu bar; 0 when nothing is saved.
static void kcSavedSize(double *w, double *h) {
	@autoreleasepool {
		*w = 0;
		*h = 0;
		NSString *key = [@"NSWindow Frame " stringByAppendingString:kcFrameName];
		NSString *s = [[NSUserDefaults standardUserDefaults] stringForKey:key];
		if (s == nil) {
			return;
		}
		NSArray<NSString *> *f = [s componentsSeparatedByString:@" "];
		if (f.count < 4) {
			return;
		}
		*w = f[2].doubleValue;
		*h = f[3].doubleValue;
		NSScreen *screen = NSScreen.screens.firstObject;
		if (screen != nil) {
			*w = MIN(*w, screen.visibleFrame.size.width);
			*h = MIN(*h, screen.visibleFrame.size.height);
		}
	}
}

// kcFitScreen fits the window inside the visible part of its screen
// (or the main screen, when it's on none: a screen since unplugged).
static void kcFitScreen(NSWindow *win) {
	NSScreen *screen = win.screen ?: NSScreen.mainScreen;
	if (screen == nil) {
		return;
	}
	NSRect v = screen.visibleFrame;
	NSRect f = win.frame;
	f.size.width = MIN(f.size.width, v.size.width);
	f.size.height = MIN(f.size.height, v.size.height);
	if (NSMaxX(f) > NSMaxX(v)) f.origin.x = NSMaxX(v) - f.size.width;
	if (f.origin.x < v.origin.x) f.origin.x = v.origin.x;
	if (NSMaxY(f) > NSMaxY(v)) f.origin.y = NSMaxY(v) - f.size.height;
	if (f.origin.y < v.origin.y) f.origin.y = v.origin.y;
	if (!NSEqualRects(f, win.frame)) {
		[win setFrame:f display:YES];
	}
}

// kcAttach puts the window back where it was last closed, fitted to the
// screen, and has AppKit save its frame from now on.
static void kcAttach(CFTypeRef viewRef) {
	NSView *view = (__bridge NSView *)viewRef;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *win = view.window;
		if (win == nil) {
			return;
		}
		// Naming the frame also restores it, as last saved; fitting it
		// after that saves the fitted one.
		[win setFrameAutosaveName:kcFrameName];
		kcFitScreen(win);
	});
}

// The menu bar. Items kc handles call kcMenuChose (menu_darwin.go) with
// their tag; the others go to AppKit (hide:, performMiniaturize:…).
extern void kcMenuChose(int tag);

@interface KcMenuTarget : NSObject
- (void)choose:(NSMenuItem *)item;
@end

@implementation KcMenuTarget
- (void)choose:(NSMenuItem *)item {
	kcMenuChose((int)item.tag);
}
@end

static NSMenu *kcBar;
static KcMenuTarget *kcTarget;

// kcMenuAdd adds an item to the menu named menu, made if it's new: a
// separator when title is "". Items run on the main thread, in order.
void kcMenuAdd(const char *menu, const char *title, const char *key, int mods, int tag, const char *sel) {
	NSString *m = [NSString stringWithUTF8String:menu];
	NSString *t = [NSString stringWithUTF8String:title];
	NSString *k = [NSString stringWithUTF8String:key];
	NSString *s = sel ? [NSString stringWithUTF8String:sel] : nil;
	dispatch_async(dispatch_get_main_queue(), ^{
		if (kcBar == nil) {
			kcBar = [[NSMenu alloc] initWithTitle:@"Main"];
			kcTarget = [KcMenuTarget new];
		}
		NSMenuItem *top = [kcBar itemWithTitle:m];
		if (top == nil) {
			top = [[NSMenuItem alloc] initWithTitle:m action:nil keyEquivalent:@""];
			top.submenu = [[NSMenu alloc] initWithTitle:m];
			[kcBar addItem:top];
		}
		NSMenu *sub = top.submenu;
		if (t.length == 0) {
			[sub addItem:[NSMenuItem separatorItem]];
			return;
		}
		if ([s isEqualToString:@"services"]) {
			NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:t action:nil keyEquivalent:@""];
			it.submenu = [[NSMenu alloc] initWithTitle:t];
			NSApp.servicesMenu = it.submenu;
			[sub addItem:it];
			return;
		}
		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:t
		                                            action:(s ? NSSelectorFromString(s) : @selector(choose:))
		                                     keyEquivalent:k];
		NSEventModifierFlags mask = 0;
		if (mods & 1) mask |= NSEventModifierFlagCommand;
		if (mods & 2) mask |= NSEventModifierFlagShift;
		if (mods & 4) mask |= NSEventModifierFlagOption;
		if (mods & 8) mask |= NSEventModifierFlagControl;
		it.keyEquivalentModifierMask = mask;
		if (s == nil) {
			it.target = kcTarget;
			it.tag = tag;
		}
		[sub addItem:it];
	});
}

// kcMenuInstall puts the menu made by kcMenuAdd in the menu bar.
void kcMenuInstall(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (kcBar == nil) {
			return;
		}
		NSApp.mainMenu = kcBar;
		NSApp.windowsMenu = [kcBar itemWithTitle:@"Window"].submenu;
		NSApp.helpMenu = [kcBar itemWithTitle:@"Help"].submenu;
	});
}

// kcAccess tells screen readers (VoiceOver) what the window shows: its
// text, with the caret at caret (in UTF-16 units) on line line, labelled
// label. Gio has no accessibility on macOS, so the view is made one text
// area here.
static void kcAccess(CFTypeRef viewRef, const char *label, const char *text, long caret, long line) {
	NSView *view = (__bridge NSView *)viewRef;
	NSString *l = [NSString stringWithUTF8String:label] ?: @"";
	NSString *v = [NSString stringWithUTF8String:text] ?: @"";
	dispatch_async(dispatch_get_main_queue(), ^{
		BOOL first = !view.isAccessibilityElement;
		if (first) {
			view.accessibilityElement = YES;
			view.accessibilityRole = NSAccessibilityTextAreaRole;
		}
		view.accessibilityLabel = l;
		BOOL changed = first || ![v isEqualToString:(NSString *)view.accessibilityValue];
		NSRange r = NSMakeRange(MIN((NSUInteger)caret, v.length), 0);
		BOOL moved = changed || !NSEqualRanges(r, view.accessibilitySelectedTextRange);
		view.accessibilityValue = v;
		view.accessibilityNumberOfCharacters = v.length;
		view.accessibilitySelectedTextRange = r;
		view.accessibilityInsertionPointLineNumber = line;
		if (changed) {
			NSAccessibilityPostNotification(view, NSAccessibilityValueChangedNotification);
		}
		if (moved) {
			NSAccessibilityPostNotification(view, NSAccessibilitySelectedTextChangedNotification);
		}
	});
}

// kcAnnounce has VoiceOver say msg: kc's footer messages.
static void kcAnnounce(CFTypeRef viewRef, const char *msg) {
	NSView *view = (__bridge NSView *)viewRef;
	NSString *m = [NSString stringWithUTF8String:msg];
	if (m == nil) {
		return;
	}
	dispatch_async(dispatch_get_main_queue(), ^{
		id el = view.window ?: (id)NSApp;
		NSAccessibilityPostNotificationWithUserInfo(el, NSAccessibilityAnnouncementRequestedNotification,
			@{NSAccessibilityAnnouncementKey: m, NSAccessibilityPriorityKey: @(NSAccessibilityPriorityHigh)});
	});
}

static void kcSetTitle(CFTypeRef viewRef, const char *title) {
	NSView *view = (__bridge NSView *)viewRef;
	NSString *t = [NSString stringWithUTF8String:title];
	dispatch_async(dispatch_get_main_queue(), ^{
		view.window.title = t ?: @"";
	});
}
*/
import "C"

import (
	"unsafe"

	"gioui.org/app"
	"gioui.org/unit"
)

// nativeWin is the macOS window behind the Gio one. AppKit itself keeps
// its size and place (in the app's defaults, as "NSWindow Frame
// KooperConsole"), so the state folder isn't needed for it.
type nativeWin struct {
	view uintptr
	g    *win // for the menu bar's choices
}

// start ties the system's window to g.
func (n *nativeWin) start(g *win) { n.g = g }

// accessible says the window can tell screen readers what it shows.
const accessible = true

// access tells screen readers the window's text, caret and label.
func (n *nativeWin) access(label, text string, caret, line int) {
	if n.view == 0 {
		return
	}
	cl, ct := C.CString(label), C.CString(text)
	defer C.free(unsafe.Pointer(cl))
	defer C.free(unsafe.Pointer(ct))
	C.kcAccess(C.CFTypeRef(n.view), cl, ct, C.long(caret), C.long(line))
}

// announce has the screen reader say msg.
func (n *nativeWin) announce(msg string) {
	if n.view == 0 {
		return
	}
	cm := C.CString(msg)
	defer C.free(unsafe.Pointer(cm))
	C.kcAnnounce(C.CFTypeRef(n.view), cm)
}

// initialSize is the size the window opens at: as it was last closed, or
// def the first time.
func (n *nativeWin) initialSize(_ string, def [2]unit.Dp) [2]unit.Dp {
	var w, h C.double
	C.kcSavedSize(&w, &h)
	if w < 100 || h < 100 {
		return def
	}
	// The window's points are Gio's Dp on macOS.
	return [2]unit.Dp{unit.Dp(w), unit.Dp(h)}
}

// viewEvent hands over the window's view once AppKit has made it.
func (n *nativeWin) viewEvent(e app.ViewEvent) {
	v, ok := e.(app.AppKitViewEvent)
	if !ok {
		return
	}
	n.view = v.View
	if v.View != 0 {
		C.kcAttach(C.CFTypeRef(v.View))
		if n.g != nil && chooser.Load() == nil {
			installMenu(n.g)
		}
	}
}

// setTitle titles the window. It goes to AppKit directly: Gio's
// Window.Option also sets the window's size again, and uses the main
// screen's scale to do it, so with two screens of different scales each
// new title doubled (or halved) the window.
func (n *nativeWin) setTitle(w *app.Window, title string) {
	if n.view == 0 {
		w.Option(app.Title(title))
		return
	}
	cs := C.CString(title)
	defer C.free(unsafe.Pointer(cs))
	C.kcSetTitle(C.CFTypeRef(n.view), cs)
}

// configured notes the window's size, for saving; AppKit does that here.
func (n *nativeWin) configured(app.Config) {}

// save keeps the window's size for next time; AppKit does that here.
func (n *nativeWin) save(string, unit.Metric) {}
