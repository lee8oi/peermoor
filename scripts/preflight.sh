#!/bin/sh
# preflight.sh — one plainly named readiness check before serve/capture
# work. Replaces ad-hoc environment poking in agent commands: run this
# instead of raw ss/ls-style checks. Exits 0 when the basics are ready.
set -eu
cd "$(dirname "$0")/.."

fail=0
say() { printf 'preflight: %s\n' "$1"; }

[ -d tmp ]        || { say "tmp/ missing — create it first"; fail=1; }
command -v go  >/dev/null 2>&1 || { say "go not found on PATH"; fail=1; }
command -v node >/dev/null 2>&1 || { say "node not found on PATH"; fail=1; }
command -v npm >/dev/null 2>&1 || { say "npm not found on PATH"; fail=1; }

if [ -d node_modules/playwright ]; then
  say "npm deps present (playwright)"
else
  say "npm deps not installed — run: npm install"
  fail=1
fi

[ -x scripts/screens.mjs ] || [ -f scripts/screens.mjs ] || { say "scripts/screens.mjs missing"; fail=1; }

if [ "$fail" -eq 0 ]; then
  say "OK — ready. Start the dev server with ./test-serve.sh (it reports its own bind errors), then use: npm run screens"
  exit 0
fi
say "NOT READY — fix the lines above"
exit 1
