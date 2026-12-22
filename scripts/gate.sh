#!/bin/bash
# gate.sh: everything a change must pass: vet and the tests of each module, the web build, and the
# screens' specs at both widths. It prints what failed, and one last line. GATE=go, web or e2e runs one
# part. JOBS (4) is how many share the work; CRM_PORT (8046) is the first port of the specs' CRMs.
set -uo pipefail
cd "$(dirname "$0")/.."
root=$PWD part=${GATE:-all} jobs=${JOBS:-4} port=${CRM_PORT:-8046}
# The demo company is in Denver, and the specs read its day off the browser's clock.
export TZ=America/Denver work CRM_SEAL_KEY='demo-only-seal-key-never-for-real-data-5f3a9c'
work=$(mktemp -d "${TMPDIR:-/tmp}/gate.XXXX")
trap 'kill $(cat "$work"/*.pid 2>/dev/null) 2>/dev/null; wait; rm -rf "$work"' EXIT
export TMPDIR=$work

run() {
  local name=$1 log=$work/$1.log
  shift
  "$@" >"$log" 2>&1 && return
  touch "$work/failed"
  echo "FAILED: $name"
  grep -avE '^[0-9]{4}/[0-9]{2}/[0-9]{2} ' "$log" | grep -aE -A12 '^ *--- FAIL|^panic:|^  [0-9]+\) |\.go:[0-9]+:[0-9]+: |ERROR|^Error' | cut -c1-400 | head -150
}

shard() { cd "$1" && run "$(basename "$1")-$3" "$2" -test.timeout 10m -test.run "^($4)\$"; }
export -f run shard

go_tests() {
  local module dir pkg test
  for module in go.mod base/go.mod; do
    cd "$(dirname "$module")"
    run "vet $(dirname "$module" | tr / -)" go vet ./...
    while read -r dir pkg; do
      test=$work/${pkg//\//-}.test
      run "build ${pkg//\//-}" go test -c -o "$test" "$pkg"
      [ -f "$test" ] && (cd "$dir" && "$test" -test.list .) | grep -E '^(Test|Fuzz|Example)' | xargs -n 30 | tr ' ' '|' | awk -v at="$dir $test" '{ print at, NR, $0 }'
    done < <(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}} {{.ImportPath}}{{end}}' ./...) >>"$work/shards"
    cd "$root"
  done
  sort -r "$work/shards" | xargs -P "$jobs" -L 1 bash -c 'shard "$@"' _
}

web_build() {
  [ -d web/node_modules ] || run "npm ci" npm --prefix web ci
  run "web build" npm --prefix web run build
}

specs() {
  local app=$work/app i width urls waiting=
  mkdir "$app" && ln -s "$root"/* "$app" && rm -f "$app/llocal.json" "$app/server"
  sed 's/"build": .*/"build": "true",/' llocal.json >"$app/llocal.json"
  run "server build" go build -o "$app/server" . && run "llocal-dev build" go build -o "$work/llocal-dev" llocal.app/kit/cmd/llocal-dev
  CRM_SEED=$work/seed run "seed" go test -run TestSeed -count=1 ./app
  cd web
  # Each width has CRMs of its own, fresh from the seed: the Recycle Bin one leaves is not the other's.
  for width in d1280 p390; do
    urls=
    for i in $(seq $(((jobs + 1) / 2))); do
      crm $port
      urls=$urls${urls:+,}http://127.0.0.1:$port
      port=$((port + 1))
    done
    CRM_URL=$urls run "specs $width" npx playwright test --project=$width --timeout=90000 --retries=1 --reporter=line --output="$work/$width" "$@" &
    waiting="$waiting $!"
  done
  wait $waiting
  awk '/^  [0-9]+ /{p=0} p{print "passed only when run again:" $0} / flaky$/{p=1}' "$work"/specs*.log
  cd "$root"
}

crm() {
  cp -r "$work/seed" "$work/data-$1"
  (cd "$work/app" && exec "$work/llocal-dev" -addr "127.0.0.1:$1" -data "$work/data-$1" -people "$root/web/e2e/people.json") >"$work/crm-$1.log" 2>&1 &
  echo $! >"$work/crm-$1.pid"
  run "crm $1" curl -sf -o /dev/null --retry 60 --retry-delay 1 --retry-all-errors "http://127.0.0.1:$1/api/catalog"
}

case $part in
  go) go_tests ;;
  web) web_build ;;
  e2e) web_build && specs "$@" ;;
  all)
    web_build &
    go_tests
    wait $!
    specs
    ;;
esac
if [ -f "$work/failed" ]; then echo "GATE $part: FAILED in ${SECONDS}s"; exit 1; fi
echo "GATE $part: passed in ${SECONDS}s"
