#!/bin/sh
# Builds dist/wikipedia-it.ndp with a pinned TinyGo image, under the shared
# dev-01 heavy-build lock. The plugin ID is the file name: "wikipedia-it".
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
image=${TINYGO_IMAGE:-tinygo/tinygo:0.45.0}
mkdir -p "$here/dist"
flock /tmp/dev-heavy-build.lock docker run --rm --memory 3g --cpus 4 \
  -u "$(id -u):$(id -g)" -e HOME=/tmp -e GOCACHE=/tmp/gocache -e GOMODCACHE=/tmp/gomod \
  -v "$here:/src" -w /src "$image" \
  tinygo build -o dist/plugin.wasm -target wasip1 -buildmode=c-shared .
rm -f "$here/dist/wikipedia-it.ndp"
(cd "$here" && zip -X -j dist/wikipedia-it.ndp manifest.json dist/plugin.wasm >/dev/null)
sha256sum "$here/dist/wikipedia-it.ndp"
