#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The plugin ships the stack skills
# plan: {"id":"SC-1","title":"The plugin ships the stack skills","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 List the skills and their names
# plan: {"id":"SC-1.1","kind":"cli","name":"List the skills and their names","cli":{"command":"bash","args":["-c","set -o pipefail; for f in agents/claude-code/skills/*/SKILL.md; do d=$(basename $(dirname $f)); n=$(sed -n 2p $f | sed 's/^name: //'); echo \"$d $n\"; done | jq -Rsc 'split(\"\\n\") | map(select(. != \"\") | split(\" \")) | {skills: map(.[0]), named: all(.[0] == .[1])}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.skills","op":"equals","value":["explain","features","plan","review","scope","stack-data","stack-debug","stack-onboard","stack-up","verify"]},{"subject":"json","path":"$.named","op":"equals","value":true}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; for f in agents/claude-code/skills/*/SKILL.md; do d=$(basename $(dirname $f)); n=$(sed -n 2p $f | sed '\''s/^name: //'\''); echo "$d $n"; done | jq -Rsc '\''split("\n") | map(select(. != "") | split(" ")) | {skills: map(.[0]), named: all(.[0] == .[1])}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.skills' equals '["explain","features","plan","review","scope","stack-data","stack-debug","stack-onboard","stack-up","verify"]'
	ps_expect json '.named' equals 'true'
}

# step: SC-1.2 Read the plugin file
# plan: {"id":"SC-1.2","kind":"cli","name":"Read the plugin file","cli":{"command":"bash","args":["-c","set -o pipefail; jq -c '{name, stack: (.description | test(\"stack-onboard, stack-up, stack-debug and stack-data\"))}' agents/claude-code/.claude-plugin/plugin.json"]},"expect":[{"subject":"json","path":"$.name","op":"equals","value":"proofstack"},{"subject":"json","path":"$.stack","op":"equals","value":true}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; jq -c '\''{name, stack: (.description | test("stack-onboard, stack-up, stack-debug and stack-data"))}'\'' agents/claude-code/.claude-plugin/plugin.json'
	[ "${1:-}" != request ] || return 0
	ps_expect json '.name' equals '"proofstack"'
	ps_expect json '.stack' equals 'true'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
