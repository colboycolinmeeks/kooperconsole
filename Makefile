# Kooper Console (kc) — development Makefile. Run `make help` for the list of targets.

BINARY   := kc
PKG      := ./cmd/kc
BIN_DIR  := bin
DIST_DIR := dist
DEPLOY_DIR ?= $(HOME)/git/bin

GO       ?= go
# The version lives in internal/version/version.go (const Version); the git
# commit is recorded by Go itself and the build date is stamped here.
VERSION  ?= $(shell sed -n 's/^const Version = "\(.*\)"/\1/p' internal/version/version.go)
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
VERSION_PKG := $(shell $(GO) list -m)/internal/version
LDFLAGS  := -s -w -X $(VERSION_PKG).BuildDate=$(BUILD_DATE)
GOFLAGS  ?=

# Platforms for `make release`.
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 freebsd/amd64 windows/amd64 windows/arm64

# The window needs cgo, except on Windows. `make release` uses cgo where
# this machine can (macOS builds on a Mac; Linux for its own architecture),
# and otherwise builds kc without its window: kc --tui only.
HOST_OS   := $(shell $(GO) env GOHOSTOS)
HOST_ARCH := $(shell $(GO) env GOHOSTARCH)

# Host executable suffix (.exe on Windows).
EXE := $(shell $(GO) env GOEXE)

# Arguments for `make run`.
ARGS ?=

.DEFAULT_GOAL := build

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"; printf "Usage: make \033[36m<target>\033[0m\n\n"} \
		/^[a-zA-Z_-]+:.*##/ { printf "  \033[36m%-13s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

.PHONY: build
build: ## Build ./bin/kc
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(BIN_DIR)/$(BINARY)$(EXE) $(PKG)

# The macOS app: Kooper Console.app, with the icon, around bin/kc.
APP := $(BIN_DIR)/Kooper Console.app

# The certificate `make app` signs with, so macOS keeps the permissions given
# to the app (Accessibility…) when it's rebuilt: KC_SIGN_IDENTITY, else a
# certificate called "kc dev" if the keychain has one (see
# docs/development.md), else none: signed ad hoc, which macOS sees as a new
# app at every build.
KC_SIGN_IDENTITY ?= $(shell security find-identity -p codesigning 2>/dev/null | grep -q '"kc dev"' && echo "kc dev")

.PHONY: app
app: build ## Build the macOS app, bin/Kooper Console.app (macOS only)
	@[ "$$($(GO) env GOOS)" = darwin ] || { echo "make app is for macOS"; exit 1; }
	rm -rf "$(APP)"
	mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources"
	cp $(BIN_DIR)/$(BINARY) "$(APP)/Contents/MacOS/$(BINARY)"
	cp assets/kc.icns "$(APP)/Contents/Resources/kc.icns"
	sed 's/@VERSION@/$(VERSION)/g' assets/Info.plist > "$(APP)/Contents/Info.plist"
	codesign --force --sign "$(or $(KC_SIGN_IDENTITY),-)" "$(APP)"
	@echo "built $(APP), signed $(if $(KC_SIGN_IDENTITY),with \"$(KC_SIGN_IDENTITY)\",ad hoc): open it, or copy it to /Applications"

.PHONY: macos-app
macos-app: ## Build the universal macOS app into ./dist, signed and notarised given credentials (see docs/development.md)
	./scripts/macos-app.sh $(VERSION) '$(LDFLAGS)'

# On Linux (a Chromebook too) the app is kc itself and a launcher entry. The
# entry names the copy installed here in full: launchers don't have your
# shell's PATH, so a plain "kc" may be missing, or an older copy elsewhere.
.PHONY: install-app
ifeq ($(HOST_OS),darwin)
install-app: app ## Build and install the app: /Applications on macOS; ~/git/bin and the app menu on Linux
	rm -rf "/Applications/Kooper Console.app"
	cp -R "$(APP)" /Applications/
	@echo "installed /Applications/Kooper Console.app"
else ifeq ($(HOST_OS),windows)
install-app:
	@echo "make install-app is for macOS and Linux; on Windows use: make install"; exit 1
else
install-app: build
	$(MAKE) deploy
	$(MAKE) install-desktop DESKTOP_EXEC="$(abspath $(DEPLOY_DIR))/$(BINARY)"
	@echo "installed Kooper Console $(VERSION): quit kc if it's open, then open it again"
endif

# Linux: the launcher entry and icon, for the desktop's app menu.
APPS_DIR  ?= $(HOME)/.local/share/applications
ICONS_DIR ?= $(HOME)/.local/share/icons/hicolor

# What the launcher entry runs.
DESKTOP_EXEC ?= kc

.PHONY: install-desktop
install-desktop: ## Linux: add Kooper Console to the desktop's app menu (kc must be on PATH)
	@[ "$$(uname -s)" != Darwin ] || { echo "make install-desktop is for Linux; on macOS use: make install-app"; exit 1; }
	install -d $(APPS_DIR) $(ICONS_DIR)/512x512/apps $(ICONS_DIR)/128x128/apps $(ICONS_DIR)/scalable/apps
	install -m 0644 assets/kooper-console.desktop $(APPS_DIR)/kooper-console.desktop
	sed -i.bak 's|^Exec=.*|Exec=$(DESKTOP_EXEC)|' $(APPS_DIR)/kooper-console.desktop && rm -f $(APPS_DIR)/kooper-console.desktop.bak
	install -m 0644 assets/icon-512.png $(ICONS_DIR)/512x512/apps/kooper-console.png
	install -m 0644 assets/icon-128.png $(ICONS_DIR)/128x128/apps/kooper-console.png
	install -m 0644 assets/icon.svg $(ICONS_DIR)/scalable/apps/kooper-console.svg
	if command -v update-desktop-database >/dev/null; then update-desktop-database $(APPS_DIR); fi
	@echo "installed $(APPS_DIR)/kooper-console.desktop"

# Windows: the icon, version and manifest inside kc.exe come from
# cmd/kc/rsrc_windows_*.syso, which Go links in only for Windows. The release
# workflow makes them before it builds; they aren't kept in git. go-winres is
# pinned like staticcheck and fetched by `go run` the first time.
WINRES ?= github.com/tc-hib/go-winres@v0.3.3

.PHONY: winres
winres: ## Windows: make the icon and version resources for kc.exe from assets/kc.ico
	cd cmd/kc && $(GO) run $(WINRES) simply --arch amd64,arm64 --icon ../../assets/kc.ico --manifest gui \
		--product-name "Kooper Console" --file-description "Kooper Console" \
		--product-version $(VERSION) --file-version $(VERSION) --out rsrc

.PHONY: debug
debug: ## Build ./bin/kc with debug symbols and the race detector
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -race -gcflags 'all=-N -l' -ldflags '-X $(VERSION_PKG).BuildDate=$(BUILD_DATE)' -o $(BIN_DIR)/$(BINARY)$(EXE) $(PKG)

.PHONY: run
run: build ## Build and run (make run ARGS="--theme bw")
	./$(BIN_DIR)/$(BINARY)$(EXE) $(ARGS)

.PHONY: test
test: ## Run the tests
	$(GO) test $(GOFLAGS) ./...

.PHONY: test-race
test-race: ## Run the tests with the race detector
	$(GO) test $(GOFLAGS) -race ./...

.PHONY: cover
cover: ## Run tests with coverage and write coverage.html
	$(GO) test $(GOFLAGS) -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "Open coverage.html to browse coverage"

.PHONY: fmt
fmt: ## Format all Go code
	gofmt -s -w .

.PHONY: fmt-check
fmt-check: ## Fail if any Go file needs formatting
	@out=$$(gofmt -s -l .); if [ -n "$$out" ]; then echo "Needs gofmt:"; echo "$$out"; exit 1; fi

.PHONY: vet
vet: ## Run go vet
	$(GO) vet ./...

# staticcheck, pinned so everyone and CI run the same checks. `go run`
# fetches it into the module cache the first time; staticcheck.conf turns
# on the checks that doc comments start with the name they describe. It's
# built with the Go that builds kc: by itself, `go run` may pick the older
# one staticcheck's own go.mod asks for, which can't read a newer Go's
# standard library.
STATICCHECK ?= honnef.co/go/tools/cmd/staticcheck@v0.8.2

.PHONY: lint
lint: vet ## Run go vet and staticcheck (pinned; see staticcheck.conf)
	GOTOOLCHAIN=$$($(GO) env GOVERSION) $(GO) run $(STATICCHECK) ./...

# govulncheck, pinned and built like staticcheck, looks up what kc calls in
# Go's vulnerability database. It isn't part of check: it needs the network,
# and can start failing without any change here.
GOVULNCHECK ?= golang.org/x/vuln/cmd/govulncheck@v1.11.0

.PHONY: vuln
vuln: ## Look for known vulnerabilities in the dependencies and Go (govulncheck, pinned)
	GOTOOLCHAIN=$$($(GO) env GOVERSION) $(GO) run $(GOVULNCHECK) ./...

.PHONY: tidy
tidy: ## Tidy go.mod / go.sum
	$(GO) mod tidy

.PHONY: deps
deps: ## Download module dependencies
	$(GO) mod download

.PHONY: check
check: fmt-check lint test-race ## Everything CI should run: format check, vet, staticcheck, tests with the race detector

.PHONY: install
install: ## Install kc into $GOBIN (or $GOPATH/bin)
	@dir="$$($(GO) env GOBIN)"; [ -n "$$dir" ] || dir="$$($(GO) env GOPATH)/bin"; \
	mkdir -p "$$dir" && \
	$(GO) build $(GOFLAGS) -trimpath -ldflags '$(LDFLAGS)' -o "$$dir/$(BINARY)$(EXE)" $(PKG) && \
	echo "installed $$dir/$(BINARY)$(EXE)"

.PHONY: uninstall
uninstall: ## Remove kc from $GOBIN (or $GOPATH/bin)
	@dir="$$($(GO) env GOBIN)"; [ -n "$$dir" ] || dir="$$($(GO) env GOPATH)/bin"; \
	rm -f "$$dir/$(BINARY)$(EXE)" && echo "removed $$dir/$(BINARY)$(EXE)"

.PHONY: deploy
deploy: ## Copy bin/kc to $(DEPLOY_DIR) (default ~/git/bin); run make build first
	install -d $(DEPLOY_DIR)
	install -m 0755 $(BIN_DIR)/$(BINARY)$(EXE) $(DEPLOY_DIR)/$(BINARY)$(EXE)
	@echo "deployed $(BINARY) to $(DEPLOY_DIR)"

# kc.exe is signed if the WINDOWS_SIGN_* variables name a certificate (see
# scripts/windows-sign.sh).
.PHONY: release
release: ## Cross-compile for all PLATFORMS into ./dist
	@mkdir -p $(DIST_DIR)
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		out=$(DIST_DIR)/$(BINARY)-$(VERSION)-$$os-$$arch$$ext; \
		echo "  $$out"; \
		cgo=0; if [ $$os = $(HOST_OS) ] && { [ $$os = darwin ] || [ $$arch = $(HOST_ARCH) ]; }; then cgo=1; fi; \
		CGO_ENABLED=$$cgo GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $$out $(PKG) || exit 1; \
		if [ $$os = windows ] && [ -n "$$WINDOWS_SIGN_STORETYPE" ]; then ./scripts/windows-sign.sh $$out || exit 1; fi; \
	done

# Files shipped in every release archive next to the binary.
DIST_DOCS := README.md CHANGELOG.md LICENSE NOTICE THIRD_PARTY_LICENSES.md

# zip for Windows archives; Python's zipfile if zip isn't installed.
ZIP := $(shell command -v zip >/dev/null 2>&1 && echo 'zip -qr' || echo 'python3 -m zipfile -c')

.PHONY: package
package: clean-dist release release-notes ## Build release archives, SHA256SUMS and release notes in ./dist
	@cd $(DIST_DIR) && for f in $(BINARY)-$(VERSION)-*; do \
		base=$${f%.exe}; ext=; [ "$$f" != "$$base" ] && ext=.exe; \
		mkdir -p pkg/$$base && mv $$f pkg/$$base/$(BINARY)$$ext && cp $(addprefix ../,$(DIST_DOCS)) pkg/$$base/ || exit 1; \
		case $$base in *-linux-*|*-freebsd-*) cp ../assets/kooper-console.desktop pkg/$$base/ && cp ../assets/icon-512.png pkg/$$base/kooper-console.png;; esac; \
		if [ -n "$$ext" ]; then (cd pkg && $(ZIP) ../$$base.zip $$base) && echo "  $(DIST_DIR)/$$base.zip"; \
		else (cd pkg && tar -czf ../$$base.tar.gz $$base) && echo "  $(DIST_DIR)/$$base.tar.gz"; fi || exit 1; \
	done; rm -rf pkg
	@cd $(DIST_DIR) && if command -v sha256sum >/dev/null 2>&1; then sha256sum $(BINARY)-$(VERSION)-*; \
		else shasum -a 256 $(BINARY)-$(VERSION)-*; fi > SHA256SUMS
	@echo "  $(DIST_DIR)/SHA256SUMS"

.PHONY: release-notes
release-notes: ## Write the notes for this version to dist/RELEASE_NOTES.md
	@mkdir -p $(DIST_DIR)
	$(GO) run $(PKG) --release-notes $(VERSION) > $(DIST_DIR)/RELEASE_NOTES.md

.PHONY: screenshots
screenshots: ## Redraw the README's screenshot and the social preview in docs/images (needs zsh, git and npm)
	@mkdir -p docs/images
	KC_SCREENSHOTS="$(CURDIR)/docs/images" $(GO) test $(GOFLAGS) -count=1 -run '^TestScreenshots$$' ./internal/gui

.PHONY: packages
packages: ## After publishing a release: update the Homebrew cask and winget manifest from its SHA256SUMS
	./scripts/packages.sh $(VERSION)

.PHONY: clean-dist
clean-dist:
	rm -rf $(DIST_DIR)

.PHONY: docs
docs: licenses ## Regenerate CHANGELOG.md and THIRD_PARTY_LICENSES.md
	$(GO) run $(PKG) --changelog > CHANGELOG.md
	@echo "updated CHANGELOG.md"

# pkgsite, pinned like staticcheck, serves the doc comments as a local
# pkg.go.dev. `go run` fetches it into the module cache the first time.
PKGSITE ?= golang.org/x/pkgsite/cmd/pkgsite@v0.8.0
GODOC_HTTP ?= localhost:6060

.PHONY: godoc
godoc: ## Browse the code's doc comments at http://localhost:6060 (pkgsite; ctrl+c stops it)
	$(GO) run $(PKGSITE) -http=$(GODOC_HTTP) -open .

# doc2go, pinned likewise, writes the same doc comments as a static HTML
# site (internal packages included) that can be hosted anywhere, such as
# GitHub Pages. Search works if pagefind is installed.
DOC2GO ?= go.abhg.dev/doc2go@v0.12.2
GODOC_DIR ?= apidocs

.PHONY: godoc-site
godoc-site: ## Write the code's doc comments as a static HTML site in ./apidocs (doc2go)
	rm -rf $(GODOC_DIR)
	$(GO) run $(DOC2GO) -internal -home $(shell $(GO) list -m) -pkg-version $(VERSION) -out $(GODOC_DIR) ./...
	@echo "open $(GODOC_DIR)/index.html"

.PHONY: licenses
licenses: ## Regenerate THIRD_PARTY_LICENSES.md from the modules compiled into kc
	@GO=$(GO) ./scripts/third-party-licenses.sh THIRD_PARTY_LICENSES.md

.PHONY: version
version: ## Print the version (from internal/version/version.go)
	@echo $(VERSION)

.PHONY: clean
clean: ## Remove build output, coverage files and the doc2go site
	rm -rf $(BIN_DIR) $(DIST_DIR) $(GODOC_DIR) coverage.out coverage.html
