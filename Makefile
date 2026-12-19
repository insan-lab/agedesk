# AgeDesk developer targets.
#
#   make test          all unit + cross-package tests (CLI tests skip if age isn't installed)
#   make test-interop  interop with the official age CLI, CCTV vectors, negative tests
#                      (fails if age / age-keygen / age-inspect are missing)
#   make test-large    streaming tests with huge files (default 10 GiB, see LARGE_SIZE)
#   make vet           go vet for linux, windows and darwin

GO         ?= go
LARGE_SIZE ?= 10GiB
# Must not be tmpfs: the ciphertext of LARGE_SIZE is written to disk.
LARGE_DIR  ?= $(CURDIR)/.large-tmp
AGE_TOOLS  := age age-keygen age-inspect

.PHONY: test test-interop test-large vet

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
