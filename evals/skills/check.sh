#!/bin/sh
# Scans every transcript under evals/skills for secrets with gitleaks: its own rules and those in
# .gitleaks.toml beside this file. Run it before committing a transcript; any finding fails it,
# printed redacted. The CRM's tests run it too wherever gitleaks is installed.
set -eu
cd "$(dirname "$0")"
exec gitleaks dir . --no-banner --redact --config .gitleaks.toml
