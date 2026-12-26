#!/bin/bash
# gate.sh: everything a change must pass: vet and the tests of each module, the web build, and the
# screens' specs, at a computer's width and the few that differ at a phone's. It prints what failed,
# and one last line. GATE=go, web or e2e runs one part; a spec's name after it runs that spec. JOBS (4)
# is how many share the work; CRM_PORT (8046) is the first port of the specs' CRMs; CRM_DATA is a data
# folder made the same day, in place of a fresh demo company. What is held to a clock is in scripts/timed.sh.
set -uo pipefail
cd "$(dirname "$0")/.."
root=$PWD part=${GATE:-all} jobs=${JOBS:-4} port=${CRM_PORT:-8046}
export TZ=America/Denver work CRM_SEAL_KEY='demo-only-seal-key-never-for-real-data-5f3a9c'
work=$(mktemp -d "${TMPDIR:-/tmp}/gate.XXXX")
trap 'kill $(cat "$work"/*.pid 2>/dev/null) 2>/dev/null; wait; [ -f "$work/failed" ] && rm -rf "$work"/{app,seed,data-*,*.test,llocal-dev,go-build*} || rm -rf "$work"' EXIT
export TMPDIR=$work
# The demo company is in Denver, dated around the day it is made: for the specs it stays midday there, so no run crosses its midnight.
midday=${CRM_CLOCK:-$(date +%F)T19:00:00Z}
unset CRM_CLOCK

run() {
  local name=$1 log=$work/$1.log
  shift
  "$@" >"$log" 2>&1 && return
  touch "$work/failed"
  echo "FAILED: $name"
  { grep -avE '^[0-9]{4}/[0-9]{2}/[0-9]{2} ' "$log" | grep -aE -A12 '^ *--- FAIL|^panic:|^  [0-9]+\) |\.go:[0-9]+:[0-9]+: |ERROR|^Error' || tail -n 20 "$log"; } | cut -c1-400 | head -150
}

shard() { cd "$1" && run "$(basename "$2" .test)-$3" "$2" -test.short -test.timeout 5m -test.run "^($4)\$"; }
export -f run shard

# Each package's tests, in as many processes as there are jobs, twice over: neighbours, which are alike, are dealt apart.
go_tests() {
  local module dir pkg test
  for module in go.mod base/go.mod; do
    cd "$(dirname "$module")"
    run "vet $(dirname "$module" | tr / -)" go vet ./...
    while read -r dir pkg; do
      test=$work/${pkg//\//-}.test
      run "build ${pkg//\//-}" go test -c -o "$test" "$pkg"
      [ -f "$test" ] && (cd "$dir" && "$test" -test.list .) | awk -v at="$dir $test" -v n=$((2 * jobs)) '
        /^(Test|Fuzz|Example)/ { s = NR % n; of[s] = (s in of ? of[s] "|" : "") $0 } END { for (s in of) print at, s, of[s] }'
    done < <(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}} {{.ImportPath}}{{end}}' ./...) >>"$work/shards"
    cd "$root"
  done
  sort -r "$work/shards" | xargs -P "$jobs" -L 1 bash -c 'shard "$@"' _
}

web_build() {
  [ -d web/node_modules ] || run "npm ci" npm --prefix web ci
  run "web build" npm --prefix web run build
  run "contrast" env -C web node src/app/base/look/contrast.mjs
  run "example build" env -C web/example npx ng build
  run "box build" npm --prefix web run build -- box
}

demo() {
  mkdir "$work/app" && ln -s "$root"/* "$work/app" && rm -f "$work/app/llocal.json" "$work/app/server"
  sed 's/"build": .*/"build": "true",/' llocal.json >"$work/app/llocal.json"
  mkdir "$work/harbor" && ln -s "$root/base/cmd/harbor/llocal.json" "$work/harbor" && ln -s "$root/web/example/dist" "$work/harbor/web"
  run "example server build" go build -o "$work/harbor/server" github.com/llocal-app/crm/base/cmd/harbor
  run "server build" go build -o "$work/app/server" . && run "llocal-dev build" go build -o "$work/llocal-dev" llocal.app/kit/cmd/llocal-dev
  if [ -n "${CRM_DATA:-}" ]; then cp -r "$CRM_DATA" "$work/seed"; else CRM_SEED=$work/seed run "seed" go test -run TestSeed -count=1 ./app; fi
}

# Every worker has a CRM of its own, fresh from the demo company; one more is empty, with one person. Beside them are the
# foundation's example app, and for each width a CRM linked to two apps that its spec stands in for, on the ports after it.
specs() {
  local urls= last=$((port + jobs)) p desk linked=$((port + jobs + 2))
  cd web
  crm "$port" -email ada.pine@gmail.com -name 'Ada Pine'
  for p in $(seq $((port + 1)) $last); do
    cp -r "$work/seed" "$work/data-$p"
    crm "$p" -people "$root/web/e2e/people.json"
    [ "$p" = $last ] || urls=$urls${urls:+,}http://127.0.0.1:$p
  done
  export CRM_EMPTY=http://127.0.0.1:$port HARBOR_URL=http://127.0.0.1:$((last + 1)) HARBOR_SEAL_KEY=$CRM_SEAL_KEY
  # What it tells people's devices goes to stand-ins that installed.spec.ts runs, one for each width.
  export HARBOR_HOSTS=fcm.googleapis.com=http://127.0.0.1:$((last + 2)),updates.push.services.mozilla.com=http://127.0.0.1:$((last + 3))
  serve harbor $((last + 1)) / -people "$root/base/cmd/harbor/people.json"
  for p in $linked $((linked + 3)); do
    cp -r "$work/seed" "$work/data-$p"
    crm "$p" -people "$root/web/e2e/people.json" -slug crm -link "yard=127.0.0.1:$((p + 1))" -link "loft=127.0.0.1:$((p + 2))"
  done
  CRM_LINKED=http://127.0.0.1:$linked CRM_URL=$urls run "specs d1280" npx playwright test --project=d1280 --pass-with-no-tests --output="$work/d1280" "$@" &
  desk=$!
  CRM_LINKED=http://127.0.0.1:$((linked + 3)) CRM_URL=http://127.0.0.1:$last run "specs p390" npx playwright test --project=p390 --pass-with-no-tests --output="$work/p390" "$@"
  wait $desk
  awk '/^  [0-9]+ /{p=0} p{print "passed only when run again:" $0} / flaky$/{p=1}' "$work"/specs*.log
  cd "$root"
}

crm() { serve app "$1" /api/catalog "${@:2}"; }

# serve FOLDER PORT PATH [llocal-dev's own]: the app in that folder, until PATH answers.
serve() {
  (cd "$work/$1" && exec "$work/llocal-dev" -addr "127.0.0.1:$2" -data "$work/data-$2" "${@:4}") >"$work/$1-$2.log" 2>&1 &
  echo $! >"$work/$1-$2.pid"
  run "$1 $2" curl -sf -o /dev/null --retry 60 --retry-delay 1 --retry-all-errors "http://127.0.0.1:$2$3"
}

case $part in
  go) go_tests ;;
  web) web_build ;;
  *)
    web_build &
    web=$!
    CRM_CLOCK=$midday demo &
    demo=$!
    [ "$part" = e2e ] || go_tests
    wait $web && wait $demo && CRM_CLOCK=$midday specs "$@"
    ;;
esac
if [ -f "$work/failed" ]; then echo "GATE $part: FAILED in ${SECONDS}s; the logs, and each page as it stood, are in $work"; exit 1; fi
echo "GATE $part: passed in ${SECONDS}s"
