# AgeDesk developer targets.
#
#   make test          all unit + cross-package tests (CLI tests skip if age isn't installed)
#   make test-interop  interop with the official age CLI, CCTV vectors, negative tests
#                      (fails if age / age-keygen / age-inspect are missing)
#   make test-large    streaming tests with huge files (default 10 GiB, see LARGE_SIZE)
#   make vet           go vet for linux, windows and darwin
#   make dev           run the app with live reload (wails dev)
#   make build-linux   production build -> build/bin/agedesk (webkit2gtk-4.1)
#   make package-linux .deb (nfpm) + AppImage (appimagetool) in dist/ from build/bin/agedesk
#   make package-windows  portable zip + NSIS installer in dist/ (cross-built; makensis optional locally)
#   make repro-check   build the Windows exe twice and compare hashes
#   make frontend-check  svelte-check + i18n key check + vitest
#   make screenshots   UI screenshots with the mock backend -> /tmp/agedesk-shots
#   make ui-check      scripted UI checks (dialog focus trap, CSP violations) in headless Firefox

GO         ?= go
LARGE_SIZE ?= 10GiB
# Must not be tmpfs: the ciphertext of LARGE_SIZE is written to disk.
LARGE_DIR  ?= $(CURDIR)/.large-tmp
AGE_TOOLS  := age age-keygen age-inspect

WAILS      ?= $(shell command -v wails 2>/dev/null || echo $(HOME)/go/bin/wails)
# Linux systems with webkit2gtk-4.1 only (D-040); override with WAILS_TAGS=.
WAILS_TAGS ?= webkit2_41
VERSION    ?= 0.1.0-dev

.PHONY: package-windows repro-check package-linux test test-interop test-large vet dev build-linux frontend-install frontend-check frontend-build screenshots ui-check

test:
	$(GO) test ./...

test-interop:
	@for b in $(AGE_TOOLS); do command -v $$b >/dev/null || { echo "$$b not on PATH (need age v1.4.0)"; exit 1; }; done
	$(GO) test -count=1 ./test/interop/ ./test/cctv/ ./test/negative/
	$(GO) test -count=1 -run 'Interop|Compat' ./internal/pack/ ./internal/inspect/

test-large:
	mkdir -p "$(LARGE_DIR)"
	AGEDESK_LARGE=1 AGEDESK_LARGE_SIZE=$(LARGE_SIZE) AGEDESK_LARGE_DIR="$(LARGE_DIR)" TMPDIR="$(LARGE_DIR)" \
		$(GO) test -count=1 -v -timeout 120m -run 'Large' ./test/large/ ./internal/crypt/ ./internal/pack/; \
		s=$$?; rm -rf "$(LARGE_DIR)"; exit $$s

vet:
	$(GO) vet ./...
	GOOS=windows $(GO) vet ./...
	GOOS=darwin $(GO) vet ./...

frontend/node_modules: frontend/package-lock.json
	cd frontend && npm ci --ignore-scripts
	touch $@

frontend-install: frontend/node_modules

frontend-check: frontend/node_modules
	cd frontend && npm run check && npm test

frontend-build: frontend/node_modules
	cd frontend && npm run build

dev: frontend/node_modules
	$(WAILS) dev -tags "$(WAILS_TAGS)"

# Reproducible flags (docs/REPRODUCIBLE.md): no VCS stamp, empty build id, trimmed paths.
build-linux: frontend/node_modules
	GOFLAGS=-buildvcs=false $(WAILS) build -platform linux/amd64 -tags "$(WAILS_TAGS)" -trimpath -clean \
		-ldflags "-s -w -buildid= -X main.version=$(VERSION)"

package-linux: build-linux
	build/linux/package-linux.sh $(VERSION)

package-windows: frontend-build
	build/windows/package-windows.sh $(VERSION)

repro-check: frontend-build
	build/repro-check.sh

screenshots: frontend/node_modules
	cd frontend && ./scripts/screenshots.sh

ui-check: frontend/node_modules
	cd frontend && ./scripts/a11y-check.sh

# F-01: reachable vulnerabilities in the Go standard library and modules (needs the module proxy; CI runs it).
GOVULNCHECK ?= golang.org/x/vuln/cmd/govulncheck@v1.11.0
.PHONY: vulncheck
vulncheck:
	$(GO) run $(GOVULNCHECK) -tags $(WAILS_TAGS) ./...
