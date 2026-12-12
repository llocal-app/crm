#!/bin/bash
# How long the CRM takes from a cold start to answering Slack: the built server started on a copy
# of a data folder of 200,000 records (CRM_COLD=folder go test -run TestAColdStartFile .), timed
# from its start to its answer to a signed request at /slack. Run from the repository's root:
#
#   scripts/coldstart.sh /path/to/the/folder [runs]           on this machine
#   CONTAINER=1 scripts/coldstart.sh /path/to/the/folder      in a container of 512 MB and one CPU
#
# Ports 8370 to 8379 only. It sends nothing outside: Slack's check of the address is answered
# by the CRM itself.
set -euo pipefail
folder=$1
runs=${2:-5}
port=8371
secret=8f742231b10e8888abcd990011ee85a5
export CRM_SEAL_KEY=demo-only-seal-key-never-for-real-data-5f3a9c
export LLOCAL_URL=https://crm.example.llocal.app
export LLOCAL_JWKS='{"keys":[{"kty":"OKP","crv":"Ed25519","kid":"k","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo","alg":"EdDSA","use":"sig"}]}'
work=$(mktemp -d "${TMPDIR:-/tmp}/coldstart.XXXX")
trap 'rm -rf "$work"' EXIT
body='{"token":"x","challenge":"c0ld","type":"url_verification"}'

if [ -n "${CONTAINER:-}" ]; then
  GOOS=linux GOARCH=$(go env GOARCH) CGO_ENABLED=0 go build -o "$work/server" .
else
  go build -o "$work/server" .
fi

now_ms() { python3 -c 'import time; print(int(time.time()*1000))'; }

for run in $(seq "$runs"); do
  rm -rf "$work/data" && mkdir -p "$work/data" && cp "$folder/app.db" "$work/data/app.db"
  start=$(now_ms)
  if [ -n "${CONTAINER:-}" ]; then
    id=$(docker run -d --rm --memory=512m --memory-swap=512m --cpus=1 -p "$port:$port" -e PORT=$port -e LLOCAL_DATA=/data -e CRM_SEAL_KEY -e LLOCAL_URL -e LLOCAL_JWKS \
      -v "$PWD:/app:ro" -v "$work/data:/data" -v "$work/server:/server:ro" -w /app golang:1.27.4-trixie /server)
  else
    PORT=$port LLOCAL_DATA="$work/data" "$work/server" >"$work/log" 2>&1 &
    id=$!
  fi
  while true; do
    stamp=$(date +%s)
    signature="v0=$(printf 'v0:%s:%s' "$stamp" "$body" | openssl dgst -sha256 -hmac "$secret" -hex | sed 's/^.* //')"
    if answer=$(curl -s --max-time 1 -H 'Content-Type: application/json' -H "X-Slack-Request-Timestamp: $stamp" -H "X-Slack-Signature: $signature" \
      --data "$body" "http://127.0.0.1:$port/slack" 2>/dev/null) && [ "$answer" = '{"challenge":"c0ld"}' ]; then
      break
    fi
    sleep 0.02
  done
  echo "run $run: $(( $(now_ms) - start )) ms from start to Slack's answer"
  if [ -n "${CONTAINER:-}" ]; then docker stop -t 1 "$id" >/dev/null; else kill "$id"; wait "$id" 2>/dev/null || true; fi
done
