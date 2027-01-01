#!/bin/sh
# test-serve.sh — build and run the LOCAL peermoor serve for testing.
#
# Builds ./peermoor from the working tree (gitignored build output),
# then serves with the shipped slice content. Prints the browser URL
# for the client before serving.
#
# Usage:  ./test-serve.sh
# Ports:  override with PEERMOOR_HTTP / PEERMOOR_TEXT if the defaults
#         are busy, e.g.  PEERMOOR_HTTP=127.0.0.1:8081 ./test-serve.sh
set -eu
cd "$(dirname "$0")"

# Project-local temp (owner 2026-12-31): every temp file stays inside
# the repo — global /tmp is retired to avoid host permission prompts.
export TMPDIR="$PWD/tmp"
mkdir -p "$TMPDIR"

HTTP_ADDR=${PEERMOOR_HTTP:-127.0.0.1:8080}
TEXT_ADDR=${PEERMOOR_TEXT:-127.0.0.1:4000}

echo "Building local serve (working tree)..."
go build -o ./peermoor ./cmd/peermoor

# Fresh checkout: the journal (data/events.jsonl) errors on the first
# tick until the state dir exists — prepare it up front.
mkdir -p data

printf '\n'
printf '  ==========================================\n'
printf '   Peermoor test serve — LOCAL build\n'
printf '  ==========================================\n'
printf '   Browser:  http://%s\n' "$HTTP_ADDR"
printf '   Text:     %s   (telnet / nc)\n' "$TEXT_ADDR"
printf '  ==========================================\n'
printf '   Content:  ./content   Data: ./data\n'
printf '   Stop:     Ctrl-C\n'
printf '\n'

exec ./peermoor serve -content content -data data \
    -http "$HTTP_ADDR" -text "$TEXT_ADDR"
