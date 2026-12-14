#!/usr/bin/env bash
# Writes demo.cast from real proofstack runs on the campaign-sync example.
# Render it with: go run . -i demo.cast -o ../../docs/proofstack.gif
# Needs proofstack and hurl on PATH and the example API running
# (go run ./examples/mockapi from the repo root).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
example="$here/../../examples/campaign-sync"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cp "$example/spec.md" "$example/ir/plan.json" "$example/vars.env" "$work/"
cd "$work"

cast="$here/demo.cast"
: > "$cast"
# The recorder keeps the colors, spinners and timing of each run.
(cd "$here" && go build -o "$work/gif" .)
rec=("$work/gif" rec --)
step() { # step COMMAND...: record the command and what it printed
  "${rec[@]}" "$@" >> "$cast"
  echo "#pause 140" >> "$cast"
}

echo "# 1. requirements, from the conversation (EARS)" >> "$cast"
step proofstack spec read spec.md
echo "# 2. the agent's test plan, as Hurl files" >> "$cast"
step proofstack emit -o tests plan.json
echo "# 3. a plan page to review" >> "$cast"
step proofstack plan -o plan.html tests
echo "# 4. run it: evidence for the ticket" >> "$cast"
step proofstack run --vars vars.env --html evidence.html tests
step proofstack publish --site site --base-url https://proofstack-ba2.pages.dev plan.html evidence.html
