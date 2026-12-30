#!/usr/bin/env bash
# Build the DIALOG server bundle from checked-out source and cryptographically locked dependencies.
# No production deployment/network listeners started.
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="${1:?usage: build-server.sh ABSOLUTE_NEW_OUTPUT_DIR}"
[[ "$out" == /* && ! -e "$out" ]] || { echo "Output must be an absolute, nonexistent path" >&2; exit 1; }
[[ "$(go version)" == *"go1.26.12 "* ]] || { echo "Expected Go 1.26.12" >&2; exit 1; }
[[ "$(node --version)" == v24.24.0 ]] || { echo "Expected Node 24.24.0" >&2; exit 1; }
export GOTOOLCHAIN=local
stage="$(mktemp -d)"
trap 'rm -rf -- "$stage"' EXIT
cp -a "$root/backend" "$stage/backend"
cp -a "$root/frontend" "$stage/frontend"
# Remove only generated output inside the fresh private stage.
rm -rf "$stage/backend/node_modules" "$stage/frontend/node_modules" "$stage/frontend/dist"
mkdir -p "$stage/runtime" "$stage/sdk"
(
 cd "$stage/backend"
 go mod download
 go mod verify
 go test ./...
 go vet ./...
 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags '-s -w' -o "$stage/runtime/dialog-alpha" .
)
(
 cd "$stage/frontend"
 python3 "$root/scripts/locked-npm-ci.py"
 ./node_modules/.bin/tsc --noEmit
 ./node_modules/.bin/vite build
)
cp "$stage/backend/livekit-sdk-package.json" "$stage/sdk/package.json"
cp "$stage/backend/livekit-sdk-lock.json" "$stage/sdk/package-lock.json"
cp "$stage/backend/lk.cjs" "$stage/sdk/lk.cjs"
(
 cd "$stage/sdk"
 python3 "$root/scripts/locked-npm-ci.py"
 node --check lk.cjs
 cmp node_modules/livekit-client/dist/livekit-client.umd.js "$stage/frontend/public/vendor/livekit-2.23.0.js"
 "$stage/frontend/node_modules/.bin/esbuild" lk.cjs --bundle --platform=node --format=cjs --target=node22 --outfile="$stage/runtime/lk-bridge.cjs"
 node --check "$stage/runtime/lk-bridge.cjs"
 # Missing config must reject without emitting tokens.
 if printf '{}\n' | node "$stage/runtime/lk-bridge.cjs" > "$stage/bad-request"; then exit 1; fi
 test ! -s "$stage/bad-request"
)
cp -a "$stage/frontend/dist" "$stage/runtime/web"
python3 - "$stage/runtime" <<'PY'
import hashlib, json, pathlib, sys
d=pathlib.Path(sys.argv[1])
m={p.relative_to(d).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(d.rglob('*')) if p.is_file()}
(d/'payload.json').write_text(json.dumps(m, sort_keys=True, indent=2)+'\n')
PY
mkdir -p "$(dirname "$out")"
mkdir -m 700 "$out"
mv "$stage/runtime" "$out/"
cp -a "$root/LICENSES" "$out/LICENSES"
cp -a "$root/LICENSE" "$root/COPYRIGHT.md" "$root/THIRD-PARTY-NOTICES.md" "$root/SBOM.cdx.json" "$out/"
mkdir "$out/notice-files"
cp -a "$root/notice-files/web" "$root/notice-files/upstream" "$root/notice-files/stage-II" "$out/notice-files/"
# Stable archive metadata and ordering, including the gzip header; preserve executability.
tar --format=gnu --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner --mode='u+rwX,go+rX,go-w' \
 -C "$out" -cf - runtime LICENSE LICENSES COPYRIGHT.md THIRD-PARTY-NOTICES.md SBOM.cdx.json notice-files \
 | gzip -n > "$out/DIALOG-0.8-SERVER-LINUX-AMD64-CANDIDATE.tar.gz"
(cd "$out" && sha256sum DIALOG-0.8-SERVER-LINUX-AMD64-CANDIDATE.tar.gz > SHA256SUMS.txt && sha256sum -c SHA256SUMS.txt)
