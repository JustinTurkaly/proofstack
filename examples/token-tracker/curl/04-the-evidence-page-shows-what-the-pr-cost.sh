#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The evidence page shows what the PR cost
# plan: {"id":"SC-4","title":"The evidence page shows what the PR cost","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Run a plan with PR 41's usage file
# plan: {"id":"SC-4.1","kind":"cli","name":"Run a plan with PR 41's usage file","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack run -o $d/run.json --html $d/e.html --usage $d/claude-honey-901-price-rounding.json examples/token-tracker/fixture > /dev/null && proofstack validate $d/run.json && sed -n '/aria-label=\"What this PR cost to build\"/,/<\\/section>/p' $d/e.html"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"What PR #41 cost to build"},{"subject":"stdout","op":"contains","value":"2, 30m of session time"},{"subject":"stdout","op":"contains","value":"5,040"},{"subject":"stdout","op":"contains","value":"40 in, 600 out, 3,800 cache read, 600 cache write"},{"subject":"stdout","op":"contains","value":"example-model-large</dt><dd>2 calls, 4,030 tokens"},{"subject":"stdout","op":"contains","value":"14 billable minutes over 3 runs"},{"subject":"stdout","op":"contains","value":"about $0.08 at $0.006 a minute"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack run -o $d/run.json --html $d/e.html --usage $d/claude-honey-901-price-rounding.json examples/token-tracker/fixture > /dev/null && proofstack validate $d/run.json && sed -n '\''/aria-label="What this PR cost to build"/,/<\/section>/p'\'' $d/e.html'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"What PR #41 cost to build"'
	ps_expect stdout '' contains '"2, 30m of session time"'
	ps_expect stdout '' contains '"5,040"'
	ps_expect stdout '' contains '"40 in, 600 out, 3,800 cache read, 600 cache write"'
	ps_expect stdout '' contains '"example-model-large</dt><dd>2 calls, 4,030 tokens"'
	ps_expect stdout '' contains '"14 billable minutes over 3 runs"'
	ps_expect stdout '' contains '"about $0.08 at $0.006 a minute"'
}

# step: SC-4.2 Write a saved run's page with the usage file
# plan: {"id":"SC-4.2","kind":"cli","name":"Write a saved run's page with the usage file","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack run -o $d/run.json examples/token-tracker/fixture > /dev/null && proofstack evidence --usage $d/claude-honey-901-rounding-docs.json -o $d/e.html $d/run.json > /dev/null && sed -n '/aria-label=\"What this PR cost to build\"/,/<\\/section>/p' $d/e.html"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"What claude/honey-901-rounding-docs cost to build"},{"subject":"stdout","op":"contains","value":"<dt>CI</dt><dd>unknown"},{"subject":"stdout","op":"contains","value":"Not measured: CI minutes"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack run -o $d/run.json examples/token-tracker/fixture > /dev/null && proofstack evidence --usage $d/claude-honey-901-rounding-docs.json -o $d/e.html $d/run.json > /dev/null && sed -n '\''/aria-label="What this PR cost to build"/,/<\/section>/p'\'' $d/e.html'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"What claude/honey-901-rounding-docs cost to build"'
	ps_expect stdout '' contains '"<dt>CI</dt><dd>unknown"'
	ps_expect stdout '' contains '"Not measured: CI minutes"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1
