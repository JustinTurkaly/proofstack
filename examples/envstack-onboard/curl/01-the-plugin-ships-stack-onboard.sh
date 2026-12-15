#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The plugin ships stack-onboard
# plan: {"id":"SC-1","title":"The plugin ships stack-onboard","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Read the skill's front matter
# plan: {"id":"SC-1.1","kind":"cli","name":"Read the skill's front matter","cli":{"command":"bash","args":["-c","set -o pipefail; sed -n 2,4p agents/claude-code/skills/stack-onboard/SKILL.md | jq -Rsc 'split(\"\\n\") | {name: (.[0] | sub(\"^name: \"; \"\")), envstack: (.[2] | contains(\"Bash(envstack:*)\")), git: (.[2] | contains(\"Bash(git:*)\"))}'"]},"expect":[{"subject":"json","path":"$.name","op":"equals","value":"stack-onboard"},{"subject":"json","path":"$.envstack","op":"equals","value":true},{"subject":"json","path":"$.git","op":"equals","value":true}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; sed -n 2,4p agents/claude-code/skills/stack-onboard/SKILL.md | jq -Rsc '\''split("\n") | {name: (.[0] | sub("^name: "; "")), envstack: (.[2] | contains("Bash(envstack:*)")), git: (.[2] | contains("Bash(git:*)"))}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect json '.name' equals '"stack-onboard"'
	ps_expect json '.envstack' equals 'true'
	ps_expect json '.git' equals 'true'
}

# step: SC-1.2 Read the plugin file
# plan: {"id":"SC-1.2","kind":"cli","name":"Read the plugin file","cli":{"command":"bash","args":["-c","set -o pipefail; jq -c '{onboard: (.description | test(\"stack-onboard\"))}' agents/claude-code/.claude-plugin/plugin.json"]},"expect":[{"subject":"json","path":"$.onboard","op":"equals","value":true}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; jq -c '\''{onboard: (.description | test("stack-onboard"))}'\'' agents/claude-code/.claude-plugin/plugin.json'
	[ "${1:-}" != request ] || return 0
	ps_expect json '.onboard' equals 'true'
}

# step: SC-1.3 Run the stack skills test
# plan: {"id":"SC-1.3","kind":"cli","name":"Run the stack skills test","cli":{"command":"bash","args":["-c","set -o pipefail; go test -count=1 -run '^TestPluginStackSkills$' -v ./cmd/envstack 2>&1 | grep -E '^(--- |ok|FAIL)'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"--- PASS: TestPluginStackSkills"}]}
step_3() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; go test -count=1 -run '\''^TestPluginStackSkills$'\'' -v ./cmd/envstack 2>&1 | grep -E '\''^(--- |ok|FAIL)'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"--- PASS: TestPluginStackSkills"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
