.PHONY: all web test

all: web
	go build -o gomii ./cmd/gomii

web: web/node_modules
	cd web && npm run build

web/node_modules: web/package-lock.json
	cd web && npm ci
	touch $@

test: web/node_modules
	go vet ./...
	go test -race ./...
	cd web && npx tsc && npm test
