#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 hook install adds the hook once and keeps the rest
# plan: {"id":"SC-4","title":"hook install adds the hook once and keeps the rest","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Install the hook twice in a repo with settings
# plan: {"id":"SC-4.1","kind":"cli","name":"Install the hook twice in a repo with settings","cli":{"command":"bash","args":["-c","set -o pipefail; d=$(mktemp -d) && mkdir \"$d/.claude\" && echo '{\"permissions\":{\"allow\":[\"Bash(ls)\"]}}' > \"$d/.claude/settings.json\" && envstack hook install --json --dir \"$d\" | jq -c '{added}' && jq -c '{allow: .permissions.allow, starts: (.hooks.SessionStart | length), runs: (.hooks.SessionStart[0].hooks[0].command | contains(\"envstack hook session-start\"))}' \"$d/.claude/settings.json\" && sum=$(md5sum < \"$d/.claude/settings.json\") && envstack hook install --json --dir \"$d\" | jq -c '{added}' && test \"$(md5sum < \"$d/.claude/settings.json\")\" = \"$sum\" && echo unchanged"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"{\"added\":true}\n{\"allow\":[\"Bash(ls)\"],\"starts\":1,\"runs\":true}\n{\"added\":false}\nunchanged\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; d=$(mktemp -d) && mkdir "$d/.claude" && echo '\''{"permissions":{"allow":["Bash(ls)"]}}'\'' > "$d/.claude/settings.json" && envstack hook install --json --dir "$d" | jq -c '\''{added}'\'' && jq -c '\''{allow: .permissions.allow, starts: (.hooks.SessionStart | length), runs: (.hooks.SessionStart[0].hooks[0].command | contains("envstack hook session-start"))}'\'' "$d/.claude/settings.json" && sum=$(md5sum < "$d/.claude/settings.json") && envstack hook install --json --dir "$d" | jq -c '\''{added}'\'' && test "$(md5sum < "$d/.claude/settings.json")" = "$sum" && echo unchanged'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"{\"added\":true}\n{\"allow\":[\"Bash(ls)\"],\"starts\":1,\"runs\":true}\n{\"added\":false}\nunchanged\n"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
