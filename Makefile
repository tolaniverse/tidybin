BEND ?= $(shell command -v bend || echo $(HOME)/.bend/bin/bend)
export BEND_NO_TELEMETRY = 1

.PHONY: all build test verify conformance verdict hooks check install

all: check build

build:
	go build -o bin/tidybin ./cmd/tidybin

install:
	go install ./cmd/tidybin

# Prove every law in LAWS.bend.
verify:
	$(BEND) PROOF.bend

# Recheck the proofs with Bend's kernel, itself proven in Lean (needs Lean 4).
verdict:
	$(BEND) PROOF.bend --verdict

# Check the Go planner and spinner against the proven Bend model.
conformance:
	go test ./internal/plan -run Conform -v

test:
	go vet ./...
	go test ./...

check: verify test

hooks:
	git config core.hooksPath .githooks
	@echo "commit gate on: every commit must pass 'make check'"
