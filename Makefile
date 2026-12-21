.PHONY: build build-linux test frontend

build:
	bash scripts/build.sh

build-linux:
	@test "$$(go env GOHOSTOS)" = linux || { echo 'Run make build-linux on Linux or in Ubuntu under WSL.' >&2; exit 1; }
	bash scripts/build.sh
	sha256sum -c bin/SHA256SUMS

test:
	go test ./...
	go vet ./...
	cd frontend && npm run lint && npm run test

frontend:
	cd frontend && npm ci && npm run build
