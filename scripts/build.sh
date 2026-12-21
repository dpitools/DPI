#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export GOPATH="$PWD/.cache/gopath"
export GOMODCACHE="$PWD/.cache/gomod"
export GOCACHE="$PWD/.cache/gobuild"
export npm_config_cache="$PWD/.cache/npm"
GOOS=$(go env GOHOSTOS)
GOARCH=$(go env GOHOSTARCH)
export GOOS GOARCH GOFLAGS="${GOFLAGS:-} -buildvcs=false"
artifacts=(native windows)
if [[ $GOOS == linux ]]; then
  export CGO_ENABLED=1
  compiler=$(go env CC)
  if ! command -v "${compiler%% *}" >/dev/null; then
    echo 'Linux capture requires cgo and a C compiler. Install build-essential on Ubuntu or set CC.' >&2
    exit 1
  fi
elif [[ $GOOS == windows ]]; then
  echo 'Use scripts/build.cmd on Windows or run this script in Ubuntu under WSL.' >&2
  exit 1
fi
(cd frontend && npm ci --no-audit --no-fund && npm run lint && npm run test && npm run build)
go test ./...
go vet ./...
mkdir -p bin
commands=(./cmd/medodpi ./cmd/client-agent ./cmd/server-agent)
go build -trimpath -o bin/ "${commands[@]}"
if [[ $GOOS == linux && $GOARCH == amd64 ]]; then
  mkdir -p bin/linux-amd64
  cp bin/medodpi bin/client-agent bin/server-agent bin/linux-amd64/
  artifacts+=(linux-amd64)
fi
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o bin/ "${commands[@]}"
# Older source bundles included this application alias. Refresh it when present
# so no executable in bin/ retains code from a previous release.
if [ -f bin/medodpi-check.exe ]; then
  cp bin/medodpi.exe bin/medodpi-check.exe
  artifacts+=(alias)
fi
node scripts/write-checksums.mjs "${artifacts[@]}"
printf 'Build passed. Native binaries and Windows amd64 executables are in bin/. Run ./bin/medodpi --data ./data\n'
