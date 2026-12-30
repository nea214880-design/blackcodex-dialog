#!/usr/bin/env bash
# Private Linux/WSL2 acceptance only. Never manage old slots or remote Docker daemons.
set -euo pipefail
umask 077
HERE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
[[ $(id -u) != 0 && -z ${SSH_CONNECTION:-}${SSH_CLIENT:-}${SSH_TTY:-} ]] || { echo 'STOP: local non-root Linux/Ubuntu shell required, not the VPS.' >&2; exit 1; }
MODE=${1:-check}
[[ "$MODE" == check || "$MODE" == start ]] || { echo "usage: $0 check | start SERVER.tar.gz TRUSTED_SHA256 [LIVEKIT.tar.gz]" >&2; exit 64; }
plan=$(python3 "$HERE/localplan.py")
if [[ "$MODE" == check ]]; then printf '%s\nPREFLIGHT_OK (no resources created)\n' "$plan"; exit; fi
[[ $# == 3 || $# == 4 ]] && [[ -f $2 && ! -L $2 && $3 =~ ^[0-9a-fA-F]{64}$ ]] || { echo "usage: $0 start SERVER.tar.gz TRUSTED_SHA256 [LIVEKIT.tar.gz]" >&2; exit 64; }
ARCHIVE=$(realpath -- "$2")
SUM=$(sha256sum -- "$ARCHIVE"); [[ ${SUM%% *} == "${3,,}" ]] || { echo 'STOP: wrong server archive checksum'; exit 1; }
printf '%s\n' SERVER_ARCHIVE_OK
read -r FRONT PRIVATE HTTPS UDP < <(python3 -c 'import json,sys;a=json.loads(sys.argv[1]);print(*(a[k] for k in ("front","private","https","udp")))' "$plan")
BASE=$(mktemp -d "$HOME/dialog08-selfhost.XXXXXXXX")
S=$BASE/slot
printf 'BASE=%s\n' "$BASE"
python3 - "$ARCHIVE" "$BASE" <<'PY'
# Materialize regular runtime files only after checking the whole trusted release digest.
import sys,tarfile,shutil,re
from pathlib import Path,PurePosixPath
arc,base=sys.argv[1:]; seen=set(); total=0
with tarfile.open(arc,'r:gz') as t:
 for f in t:
  n=PurePosixPath(f.name)
  if not n.parts or n.parts[0]!='runtime': continue
  if '..' in n.parts or not re.fullmatch(r'[A-Za-z0-9._/+ -]+',f.name) or str(n) in seen: raise SystemExit('Ambiguous runtime member')
  seen.add(str(n)); path=Path(base)/n
  if f.isdir(): path.mkdir(parents=True,exist_ok=True); continue
  total+=f.size
  if not f.isfile() or f.sparse or f.size>128*1024**2 or total>384*1024**2 or len(seen)>10000: raise SystemExit('Unsupported runtime member')
  path.parent.mkdir(parents=True,exist_ok=True)
  with t.extractfile(f) as a,path.open('xb') as b: shutil.copyfileobj(a,b)
  path.chmod(0o500 if str(n)=='runtime/dialog-alpha' else 0o400)
if 'runtime/payload.json' not in seen: raise SystemExit('Missing runtime manifest')
PY
RT_SUM=$(sha256sum -- "$BASE/runtime/payload.json"); RT_SUM=${RT_SUM%% *}
ARGS=(fetch-livekit --output "$BASE/livekit-server")
if [[ $# == 4 ]]; then ARGS+=(--archive "$(realpath -- "$4")"); fi
python3 "$HERE/dialogctl.py" "${ARGS[@]}"
T=$BASE/tls; mkdir -m 700 "$T"
openssl req -x509 -newkey rsa:3072 -nodes -days 30 -keyout "$T/ca.key" -out "$T/ca.pem" -subj '/CN=DIALOG isolated test CA' -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,keyCertSign,cRLSign' >"$BASE/cert.log" 2>&1
openssl req -new -newkey rsa:2048 -nodes -keyout "$T/leaf.key" -out "$T/leaf.csr" -subj '/CN=dialog-08.localhost' >>"$BASE/cert.log" 2>&1
printf '%s\n' 'subjectAltName=DNS:dialog-08.localhost' 'basicConstraints=critical,CA:FALSE' 'extendedKeyUsage=serverAuth' 'keyUsage=critical,digitalSignature,keyEncipherment' > "$T/leaf.ext"
openssl x509 -req -in "$T/leaf.csr" -CA "$T/ca.pem" -CAkey "$T/ca.key" -CAcreateserial -out "$T/leaf.pem" -days 14 -sha256 -extfile "$T/leaf.ext" >>"$BASE/cert.log" 2>&1
openssl verify -CAfile "$T/ca.pem" "$T/leaf.pem"
ORIGIN=https://dialog-08.localhost:$HTTPS
python3 "$HERE/dialogctl.py" init --slot "$S" --runtime "$BASE/runtime" --runtime-sha "$RT_SUM" --livekit "$BASE/livekit-server" --cert "$T/leaf.pem" --key "$T/leaf.key" --origin "$ORIGIN" --media-udp "$UDP" --front-subnet "$FRONT" --private-subnet "$PRIVATE"
python3 "$HERE/dialogctl.py" config --slot "$S"
ok=0; trap 'r=$?; if [[ $ok != 1 ]]; then python3 "$HERE/dialogctl.py" stop --slot "$S" || true; echo "FAILED: kept only the new slot at $BASE. Inspect the error; no prune."; fi; exit "$r"' EXIT
python3 "$HERE/dialogctl.py" up --slot "$S"
CURL=(curl --silent --show-error --noproxy '*' --cacert "$T/ca.pem" --resolve "dialog-08.localhost:$HTTPS:127.0.0.1" --max-time 6)
for ((i=0;i<30;i++)); do
 if "${CURL[@]}" --fail "$ORIGIN/api/health" -o "$BASE/health.json" 2>/dev/null && python3 -c 'import json,sys; assert json.load(open(sys.argv[1]))["ok"] is True' "$BASE/health.json" 2>/dev/null; then break; fi
 [[ $i -lt 29 ]] || { echo 'FAIL: verified HTTPS health not ready'; exit 1; }; sleep 1
done
[[ "$("${CURL[@]}" -o /dev/null -w '%{http_code}' "$ORIGIN/api/me")" == 401 ]]
grep -qx closed "$S/policy/registration"
[[ "$("${CURL[@]}" -o /dev/null -w '%{http_code}' -H "Origin: $ORIGIN" -H 'Content-Type: application/json' --data '{"email":"closed-probe@example.invalid","username":"closedprobe","name":"Closed","password":"Unused-local-fixture-73!"}' "$ORIGIN/api/register")" == 403 ]]
python3 "$HERE/verify-local.py" "$S"
ok=1; echo "LOCAL_HTTPS_AUTH_BOUNDARIES_PASS origin=$ORIGIN (no authenticated client or media claim)"
printf 'Stop only this stand: python3 "%s/dialogctl.py" stop --slot "%s"\n' "$HERE" "$S"
