#!/bin/sh
# shots.sh <folder>: every screen and state photographed into the folder, each width from a
# fresh seed on a CRM started for it and stopped after (playwright.config.ts), then a CRM with
# nothing in it for first run. Both widths are taken at one moment, the CRM's clock and the
# browser's stopped there (CRM_CLOCK, now unless it is set), so figures that move with the time
# read the same in a screen's two photographs. A width that fails does not stop the next: each
# step's result is said at the end. CRM_PORT moves them off 8046; the empty CRM takes the first
# free port after it.
cd "$(dirname "$0")"
out=$(cd "$1" && pwd)
port=${CRM_PORT:-8046}
CRM_CLOCK=${CRM_CLOCK:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}
export CRM_CLOCK
said=""
for width in d1280 p390; do
  if CRM_PORT=$port SHOTS=$out npx playwright test --project=$width; then said="$said\n$width: passed"; else said="$said\n$width: FAILED"; fi
done
empty=$(mktemp -d)
free=$((port + 1))
while lsof -nP -iTCP:$free -sTCP:LISTEN >/dev/null 2>&1; do free=$((free + 1)); done
(cd .. && go build -o "$empty/llocal-dev" llocal.app/kit/cmd/llocal-dev)
(cd .. && exec "$empty/llocal-dev" -addr 127.0.0.1:$free -data "$empty/data" -people web/e2e/people.json) &
crm=$!
trap 'kill $crm 2>/dev/null; rm -rf "$empty"' EXIT
until curl -sf -o /dev/null 127.0.0.1:$free/api/catalog; do sleep 1; done
if CRM_EMPTY=http://127.0.0.1:$free SHOTS=$out npx playwright test empty.spec.ts; then said="$said\nempty: passed"; else said="$said\nempty: FAILED"; fi
printf "photographed at $CRM_CLOCK:$said\n"
case "$said" in *FAILED*) exit 1 ;; esac
