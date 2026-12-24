# The gohome that the tests run, for example: make test-gohome GOHOME=~/GoHome/bin/gohome
GOHOME ?= $(shell command -v gohome)

.PHONY: all web test test-gohome record

all: web
	go build -o gomii ./cmd/gomii

web: web/node_modules
	cd web && npm run build

web/node_modules: web/package-lock.json
	cd web && npm ci
	touch $@

# Without gohome this skips the tests that need it.
test: web/node_modules
	go vet ./...
	GOMII_TEST_GOHOME="$(GOHOME)" go test -race ./...
	cd web && npx tsc && npm test

test-gohome:
	@test -x "$(GOHOME)" || { echo "Set GOHOME to a gohome with control mode."; exit 1; }
	GOMII_TEST_GOHOME="$(GOHOME)" go test -race -count=1 ./...

# Records runs of the real gohome for the tests of the web app.
record:
	@test -x "$(GOHOME)" || { echo "Set GOHOME to a gohome with control mode."; exit 1; }
	GOMII_RECORD="$(CURDIR)/web/src/testdata/runs.json" GOMII_TEST_GOHOME="$(GOHOME)" go test -count=1 -run TestRecord ./internal/runner
