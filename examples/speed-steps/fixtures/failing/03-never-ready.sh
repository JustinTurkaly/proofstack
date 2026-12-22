#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-3 Never ready
# plan: {"id":"F-3","title":"Never ready","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-3.1 A program stops before it is ready
# plan: {"id":"F-3.1","kind":"speed","name":"A program stops before it is ready","speed":{"start":{"command":"sh","args":["-c","echo no config file; exit 1"],"ready_output":"listening"},"samples":1,"rounds":1},"expect":[{"subject":"max","op":"at_most","value":1000}]}
step_1() {
	echo "a speed step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-3.1' 0 0 || exit 1
