#!/usr/bin/env bash
# Build a portable Windows x64 executable from Linux (or any host with mingw-w64).
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-1.2.20}"
CC="${CC:-x86_64-w64-mingw32-windres}"

# Prefer an explicit GO, then PATH, then the toolchains installed for this project.
if [ -z "${GO:-}" ]; then
  if command -v go >/dev/null 2>&1; then
    GO="go"
  elif [ -x "$HOME/.local/go1.26/go/bin/go" ]; then
    GO="$HOME/.local/go1.26/go/bin/go"
  elif [ -x "$HOME/.local/go-toolchain/go/bin/go" ]; then
    GO="$HOME/.local/go-toolchain/go/bin/go"
  else
    echo "error: go not found; set GO=/path/to/go" >&2
    exit 1
  fi
fi

# Reuse the module/build caches created during development when present.
if [ -d "$HOME/.local/share/collectibles-gopath" ]; then
  export GOPATH="${GOPATH:-$HOME/.local/share/collectibles-gopath}"
fi
if [ -d "$HOME/.cache/collectibles-go-build" ]; then
  export GOCACHE="${GOCACHE:-$HOME/.cache/collectibles-go-build}"
fi
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"

if ! command -v "$CC" >/dev/null 2>&1; then
  echo "error: x86_64-w64-mingw32-windres not found (install mingw-w64)" >&2
  exit 1
fi

mkdir -p dist build
python3 scripts/gen_icon.py

echo "==> compiling Windows resources"
(
  cd build
  "$CC" -c 65001 app.rc -O coff -o ../rsrc_windows_amd64.syso
)

echo "==> building Windows amd64 exe"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 "$GO" build -trimpath -tags "desktop,production" \
  -ldflags "-s -w -H windowsgui -X main.version=${VERSION}" \
  -o "dist/收藏品管理.exe" .

echo "==> verifying PE"
file "dist/收藏品管理.exe"
ls -lh "dist/收藏品管理.exe"

echo "==> packaging zip"
python3 scripts/package.py "$VERSION"

echo "done: dist/收藏品管理.exe"
