// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"sync"
	"time"
)

// The two queues between a tab and the rest of kc. Both are filled with
// t.mu held, which the UI needs to draw, so filling them must never wait:
// not for the UI to take events, nor for the program to read its input.

// maxEvents is how many notifications, and how many status reports, wait
// for the UI: past it a program is only flooding.
const maxEvents = 64

// eventQueue holds events the UI hasn't had room for, in order.
type eventQueue struct {
	mu      sync.Mutex
	waiting []Event
	sending bool // a goroutine is passing them on
}

// emit reports an event, in order, without waiting for the UI.
func (t *Term) emit(ev Event) {
	if t.events == nil {
		return
	}
	ev.Tab = t.id
	ev.At = time.Now()
	q := &t.evq
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.sending {
		select {
		case t.events <- ev:
			return
		default:
		}
		q.sending = true
		go t.passEvents()
	}
	q.waiting = addEvent(q.waiting, ev)
}

// passEvents sends the waiting events until there are none.
func (t *Term) passEvents() {
	q := &t.evq
	for {
		q.mu.Lock()
		if len(q.waiting) == 0 {
			q.waiting, q.sending = nil, false
			q.mu.Unlock()
			return
		}
		ev := q.waiting[0]
		q.waiting = q.waiting[1:]
		q.mu.Unlock()
		t.events <- ev
	}
}

// addEvent adds ev to the events waiting. Where only the latest of a kind
// matters (a bell, a title), it takes the place of one already waiting, so
// a program that pours them out can't fill the memory. What the shell
// reports about commands is all kept, and nothing moves across it.
func addEvent(waiting []Event, ev Event) []Event {
	switch ev.Kind {
	case EvBell, EvTitle, EvProgress, EvBuffer, EvTyped, EvClipboard, EvNotify, EvStatus:
	default:
		return append(waiting, ev)
	}
	n, last := 0, -1
scan:
	for i := len(waiting) - 1; i >= 0; i-- {
		switch waiting[i].Kind {
		case ev.Kind:
			n++
			if last < 0 {
				last = i
			}
		case EvPrompt, EvCommand, EvDone, EvCwd, EvHello, EvExit:
			break scan
		}
	}
	switch ev.Kind {
	case EvNotify:
		if n >= maxEvents {
			return waiting // the ones waiting say enough
		}
	case EvStatus:
		// A change of state matters (working, then done); the same state
		// again only brings it up to date.
		if n > 0 && (n >= maxEvents || waiting[last].Status.State == ev.Status.State) {
			waiting[last] = ev
			return waiting
		}
	default:
		if n > 0 {
			waiting[last] = ev
			return waiting
		}
	}
	return append(waiting, ev)
}

// maxUnread is how many bytes of key presses, mouse events and answers to
// queries wait for a program that isn't reading. More are dropped, as a
// terminal's own input buffer does. Pastes don't count towards it.
const maxUnread = 64 << 10

// input is a piece of what's sent to the program.
type input struct {
	b       []byte
	limited bool // counts towards maxUnread
}

// inputQueue holds what's waiting to be written to the program, in order.
type inputQueue struct {
	mu      sync.Mutex
	waiting []input
	unread  int           // bytes waiting that are limited
	ready   chan struct{} // has a value when something may be waiting
}

// add queues b, or drops it if it's limited and too much is waiting.
func (q *inputQueue) add(b []byte, limited bool) {
	q.mu.Lock()
	if limited {
		if q.unread+len(b) > maxUnread {
			q.mu.Unlock()
			return
		}
		q.unread += len(b)
	}
	q.waiting = append(q.waiting, input{b, limited})
	q.mu.Unlock()
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

// next takes the oldest piece, or nil if there's none.
func (q *inputQueue) next() []byte {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.waiting) == 0 {
		q.waiting = nil
		return nil
	}
	in := q.waiting[0]
	q.waiting[0].b = nil
	q.waiting = q.waiting[1:]
	if in.limited {
		q.unread -= len(in.b)
	}
	return in.b
}
