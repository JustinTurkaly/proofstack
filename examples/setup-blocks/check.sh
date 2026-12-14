#!/usr/bin/env bash
# Checks one part of setup blocks (HONEY-184) on the test folders that the
# plan's own "Write a fixture's tests" setup block emitted into $OUT.
#
#   check.sh alone|captures|params|evidence|lint-missing|lint-self
set -uo pipefail
cd "$(dirname "$0")/../.."
OUT=${PROOFSTACK_SETUP_BLOCKS_OUT:-/tmp/proofstack-setup-blocks}
fx=examples/setup-blocks/fixtures
case=${1:?case}
fail() { echo "setup-blocks $case: $1"; exit 1; }

case $case in
  alone)
    # The emitted scripts run with bash and curl alone, no proofstack.
    for f in "$OUT"/workspace/0*.sh; do
      bash "$f" >/dev/null 2>&1 || fail "$(basename "$f") failed when run by itself"
    done
    grep -q 'SC-1.workspace.account.make' "$OUT"/workspace/01-*.sh || fail "the block's steps aren't in the file" ;;
  captures)
    out=$(proofstack --json run -o "$OUT/workspace-run.json" "$OUT/workspace" 2>&1) || fail "the run failed: $out"
    jq -e '.scenarios[] | select(.id == "SC-1") | .steps | map(.id) == ["SC-1.workspace.account.make", "SC-1.workspace.open", "SC-1.1"]' "$OUT/workspace-run.json" >/dev/null ||
      fail "setup steps didn't run before the scenario's own"
    jq -e '[.scenarios[].steps[] | select(.id | endswith(".1")) | .status] == ["passed", "passed"]' "$OUT/workspace-run.json" >/dev/null ||
      fail "the scenario's own steps couldn't read what setup saved" ;;
  params)
    m=$OUT/workspace/proofstack.json
    jq -e '.groups | map(.steps) == [["SC-1.workspace.account.make", "SC-1.workspace.open"], ["SC-2.workspace.account.make", "SC-2.workspace.open"]]' "$m" >/dev/null ||
      fail "the nested block's steps aren't grouped under the outer block"
    grep -q 'acct-bob' "$OUT"/workspace/02-*.sh || fail "the outer block's param didn't reach the inner block"
    grep -q 'Open a pro workspace' "$OUT"/workspace/02-*.sh || fail "a given param wasn't used"
    grep -q 'Open a free workspace' "$OUT"/workspace/01-*.sh || fail "a param's default wasn't used" ;;
  evidence)
    proofstack run --html "$OUT/workspace.html" "$OUT/workspace" >/dev/null 2>&1 || fail "the passing run failed"
    proofstack run --html "$OUT/broken.html" "$OUT/broken-setup" >/dev/null 2>&1 && fail "the broken setup passed"
    [ "$(grep -c '<details class="setup">' "$OUT/workspace.html")" = 2 ] || fail "passing setup should show as two closed groups"
    grep -q 'Setup: A workspace with its owner' "$OUT/workspace.html" || fail "the group isn't named after the block"
    grep -q '<details class="setup" open>' "$OUT/broken.html" || fail "a failed setup step should show its group open" ;;
  lint-missing)
    out=$(proofstack lint "$fx/missing-block.json" 2>&1) && fail "lint passed a missing block"
    grep -q "missing-block.json:12: .*there is no block \"sede\"" <<<"$out" || fail "no file and line: $out" ;;
  lint-self)
    out=$(proofstack lint "$fx/self-use.json" 2>&1) && fail "lint passed a block that uses itself"
    grep -q "self-use.json:9: .*block \"loop\" uses itself" <<<"$out" || fail "no file and line: $out" ;;
  *) echo "setup-blocks: no case $case"; exit 2 ;;
esac
echo "setup-blocks $case: ok"
