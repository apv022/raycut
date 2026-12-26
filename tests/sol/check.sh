#!/bin/bash
# Run in the RayCut root with an unmodified Sol SDK checkout.
set -euo pipefail
sol=$(realpath "${1:?pass path to Sol v0.3.39 checkout}")
test "$(git -C "$sol" rev-parse HEAD)" = b43c3b95e4664198ef3bd154842953b7fa28aba3
test -z "$(git -C "$sol" status --porcelain)"
lab=$(mktemp -d)
trap 'rm -rf "$lab"' EXIT
export RAYCUT_BIN="$lab/raycut" RAYCUT_MEDIA="$lab/clip.mp4" SOL_CLI="$lab/sol"
export RAYCUT_BROWSER="node $PWD/tests/sol-browser.mjs"
CGO_ENABLED=0 go build -trimpath -o "$RAYCUT_BIN" .
ffmpeg -loglevel error -f lavfi -i testsrc2=size=320x180:rate=30 -t 4 -c:v libx264 "$RAYCUT_MEDIA"
python3 - "$sol" >"$lab/overlay.json" <<'PY'
import os, sys, json
print(json.dumps({"Replace": {sys.argv[1]+"/internal/e2e/raycut_lab_test.go":os.path.abspath("tests/sol/raycut_lab_test.go")}}))
PY
cd "$sol"
go build -o "$SOL_CLI" ./cmd/sol
go test -overlay="$lab/overlay.json" -tags raycut_lab ./internal/e2e -run '^TestRayCutHosted$' -count=1 -v
