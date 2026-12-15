#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: M-4 An Aerospike namespace that isn't there
# plan: {"id":"M-4","title":"An Aerospike namespace that isn't there","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: M-4.1 Look up in a namespace the server lacks
# plan: {"id":"M-4.1","kind":"data","name":"Look up in a namespace the server lacks","data":{"store":"aerospike","connection":"kv_url","namespace":"nope","set":"orders","key":"1"},"expect":[{"subject":"row_count","op":"equals","value":1}]}
step_1() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'M-4.1' 0 0 || exit 1
