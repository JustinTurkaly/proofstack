#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 init writes, lints and never overwrites
# plan: {"id":"SC-3","title":"init writes, lints and never overwrites","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Write a draft into a copy, then run init again
# plan: {"id":"SC-3.1","kind":"cli","name":"Write a draft into a copy, then run init again","cli":{"command":"bash","args":["-c","set -o pipefail; d=$(mktemp -d) && cp -r examples/envstack-init/repos/shop/. \"$d\" && envstack init --json --dir \"$d\" | jq -c '{written: (.written | map(split(\"/\") | last)), errors: .lint.errors}' && sum=$(md5sum < \"$d/envstack.yaml\") && { envstack init --json --dir \"$d\"; echo \"exit=$?\"; } && test \"$(md5sum < \"$d/envstack.yaml\")\" = \"$sum\" && echo unchanged"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"{\"written\":[\"envstack.yaml\",\"settings.json\"],\"errors\":0}"},{"subject":"stdout","op":"contains","value":"already exists"},{"subject":"stdout","op":"contains","value":"--force"},{"subject":"stdout","op":"contains","value":"exit=2"},{"subject":"stdout","op":"contains","value":"unchanged"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; d=$(mktemp -d) && cp -r examples/envstack-init/repos/shop/. "$d" && envstack init --json --dir "$d" | jq -c '\''{written: (.written | map(split("/") | last)), errors: .lint.errors}'\'' && sum=$(md5sum < "$d/envstack.yaml") && { envstack init --json --dir "$d"; echo "exit=$?"; } && test "$(md5sum < "$d/envstack.yaml")" = "$sum" && echo unchanged'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"{\"written\":[\"envstack.yaml\",\"settings.json\"],\"errors\":0}"'
	ps_expect stdout '' contains '"already exists"'
	ps_expect stdout '' contains '"--force"'
	ps_expect stdout '' contains '"exit=2"'
	ps_expect stdout '' contains '"unchanged"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
