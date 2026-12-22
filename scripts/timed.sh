#!/bin/bash
# timed.sh: what the gate leaves out, because it is held to a clock or takes minutes: every test whole,
# with the plans' steps and the proof's figures on the large file, the scripts that seed the outside
# systems, and what a start, an idle tick and a thousand messages cost. On a quiet machine, before a
# release and after a change to the engine's SQL.
set -uo pipefail
cd "$(dirname "$0")/.."
export CRM_IDLE=1 CRM_MEASURE=1
go test -v -timeout 60m ./engine ./app 2>&1 | grep -aE '^ *--- FAIL|^(ok|FAIL|panic)|_test\.go:[0-9]+: '
