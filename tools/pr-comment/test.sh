#!/usr/bin/env bash
# Checks pr-comment.sh against the files in testdata.
set -euo pipefail
cd "$(dirname "$0")"
d=testdata s=https://example.pages.dev
fail() { echo "pr-comment: $1"; echo "$out"; exit 1; }

out=$(./pr-comment.sh $s "honey-136-ad-groups Add ad groups" $d/mine-published.json:$d/mine-run.json $d/other-published.json:$d/other-run.json)
grep -q '^<!-- proofstack-pages -->$' <<<"$out" || fail "no marker"
grep -q '❌ HONEY-136 · Create a campaign' <<<"$out" || fail "own plan missing"
grep -q '3 passed, 1 failed, 0 errored, 1 skipped' <<<"$out" || fail "no step counts"
grep -qF 'SC-2.1 Save the &lt;group&gt;: failed, expected 201, got 400' <<<"$out" || fail "failed step not shown, or not escaped"
grep -q 'HONEY-136/recording-1.gif' <<<"$out" || fail "own recording missing"
! grep -q 'HONEY-150' <<<"$out" || fail "another plan's links or recording shown"
grep -q '^All 1 other plan passed too.$' <<<"$out" || fail "no line for the rest"

out=$(./pr-comment.sh $s "HONEY-136" $d/mine-published.json $d/other-published.json:$d/other-run.json $d/broken-published.json:$d/broken-run.json)
grep -q '2 other plans ran as a check; 1 failed:' <<<"$out" || fail "failed others not counted"
grep -q '^- \*\*HONEY-151\*\* errored: \[evidence\](https://example.pages.dev/HONEY-151/evidence-3.html)$' <<<"$out" || fail "failed other not linked"
grep -q '\[plan\](https://example.pages.dev/HONEY-136/plan-1.html)' <<<"$out" || fail "own plan without a run lost its links"

out=$(./pr-comment.sh $s "fix-typo Fix a typo" $d/other-published.json:$d/other-run.json)
grep -q 'This PR names no ticket' <<<"$out" || fail "no note when the PR names no ticket"
grep -q 'All 1 other plan passed too.' <<<"$out" || fail "summary missing"

out=$(./pr-comment.sh $s "HONEY-999 work" $d/other-published.json:$d/other-run.json)
grep -q 'No plan here is for HONEY-999.' <<<"$out" || fail "no note when no plan matches"
echo "pr-comment: ok"
