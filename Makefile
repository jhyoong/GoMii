# The gohome that the tests run, for example: make test-gohome GOHOME=~/GoHome/bin/gohome
GOHOME ?= $(shell command -v gohome)

.PHONY: all web test test-gohome record image test-image \
	test-container test-container-go test-container-web test-container-stop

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

# Another gohome for the image, for example: make image GOHOME_IMAGE=gohome-dev:slim
BASE = $(if $(GOHOME_IMAGE),--build-arg GOHOME_IMAGE=$(GOHOME_IMAGE))

image:
	docker build $(BASE) --target final -t gomii:local .

# All tests in the container. With -j3 the parts run side by side.
test-container: test-container-go test-container-web test-container-stop

test-image:
	docker build $(BASE) --target test -t gomii:test .

test-container-go: test-image
	docker run --rm --init gomii:test sh -c 'go vet ./... && GOMII_TEST_GOHOME=/usr/local/bin/gohome go test -race ./...'

test-container-web: test-image
	docker run --rm --init gomii:test sh -c 'cd web && npx tsc && npm test'

# On its own, because docker/run.sh ends every gohome in the container.
test-container-stop: test-image
	docker run --rm --init -e GOMII_TEST_STOP=1 -e GOMII_TEST_GOHOME=/usr/local/bin/gohome gomii:test \
		go test -race -count=1 -v -run TestContainerStop ./cmd/gomii
