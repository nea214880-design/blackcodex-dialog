#!/usr/bin/env bash
# Synthetic accounts, real disposable PostgreSQL and HTTP. No media or external traffic.
set -euo pipefail
root="$(cd -- "$(dirname -- "$0")/.." && pwd -P)"
: "${DIALOG_04_PG_BIN:?Absolute directory containing PostgreSQL 16 binaries}"
go="${DIALOG_04_GO:-$(command -v go)}"
node="${DIALOG_04_NODE:-$(command -v node)}"
pg="$DIALOG_04_PG_BIN"
[[ "$pg" = /* && "$go" = /* && "$node" = /* ]]
umask 077
tmp="$(mktemp -d)"
clean() {
 if [[ -n "${pgpid:-}" ]]; then kill -INT "$pgpid" 2>/dev/null || true; wait "$pgpid" || true; fi
 rm -rf -- "$tmp"
}
trap clean EXIT
pw="$(python3 -c 'import secrets;print(secrets.token_hex(18))')"
printf '%s\n' "$pw" >"$tmp/pw"
"$pg/initdb" -D "$tmp/pg" --no-locale -E UTF8 -U dialog04 -A scram-sha-256 --pwfile="$tmp/pw" >"$tmp/init.log" 2>&1
printf 'CREATE DATABASE dialog_r1_fixture;\n' | "$pg/postgres" --single -D "$tmp/pg" postgres >"$tmp/createdb.log" 2>&1
port="$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')"
"$pg/postgres" -D "$tmp/pg" -h 127.0.0.1 -p "$port" -c unix_socket_directories= >"$tmp/pg.log" 2>&1 & pgpid=$!
for i in $(seq 1 50); do
  if grep -q 'ready to accept connections' "$tmp/pg.log"; then break; fi
  kill -0 "$pgpid" 2>/dev/null || { echo 'Disposable PostgreSQL did not start'; exit 2; }
  sleep .1
done
grep -q 'ready to accept connections' "$tmp/pg.log"
cp "$root/qa/testdata/roomservice-signaling-only.cjs" "$tmp/roomservice.cjs"
cd "$root/backend"
export DIALOG_LK_NODE="$node" DIALOG_LK_BRIDGE="$tmp/roomservice.cjs" DIALOG_LK_URL=ws://127.0.0.1:19077
export DIALOG_LK_KEY=dialog-fixture DIALOG_LK_SECRET="$(python3 -c 'import secrets;print(secrets.token_hex(24))')"
export DIALOG_04_TEST_DSN="postgres://dialog04:$pw@127.0.0.1:$port/postgres?sslmode=disable"
export DIALOG_R1_TEST_DSN="postgres://dialog04:$pw@127.0.0.1:$port/dialog_r1_fixture?sslmode=disable"
export GOTOOLCHAIN=local GOPROXY=off
"$go" test -p 2 -count=1 -run '^(TestEyePostgres|TestVoiceLifecyclePostgres)$' -v ./...
