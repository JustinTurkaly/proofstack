#!/usr/bin/env bash
# Writes envstack.cast from real envstack runs on the envstack-up example:
# Redis and a seed step in Compose, and one Go service on the host.
# Needs envstack and Docker with Compose.
# Render it with: go run . -i envstack.cast -o ../../docs/envstack.gif -title envstack
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
stack="$here/../../examples/envstack-up/stack"
trap 'rm -rf "$work" "$stack/.envstack"' EXIT
# The service builds with the repo's go.mod, so run in the example itself.
cd "$stack"

cast="$here/envstack.cast"
: > "$cast"
(cd "$here" && go build -o "$work/gif" .)
rec=("$work/gif" rec --)
step() { # step COMMAND...: record the command and what it printed
  "${rec[@]}" "$@" >> "$cast"
  echo "#pause 160" >> "$cast"
}

echo "# start the dependencies and services, then prove they're healthy" >> "$cast"
step envstack up
echo "# check it all again, restarting nothing" >> "$cast"
step envstack health
step envstack down
