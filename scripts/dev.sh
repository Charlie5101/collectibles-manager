#!/usr/bin/env bash
# Run the app in browser mode for local development.
set -euo pipefail
cd "$(dirname "$0")/.."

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
if [ -d "$HOME/.local/share/collectibles-gopath" ]; then
  export GOPATH="${GOPATH:-$HOME/.local/share/collectibles-gopath}"
fi
if [ -d "$HOME/.cache/collectibles-go-build" ]; then
  export GOCACHE="${GOCACHE:-$HOME/.cache/collectibles-go-build}"
fi
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"

"$GO" run . --data .devdata --port "${PORT:-8787}"
