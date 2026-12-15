#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: R-1 Customers in the jsonfile store
# plan: {"id":"R-1","title":"Customers in the jsonfile store","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: R-1.1 Acme is a pro customer
# plan: {"id":"R-1.1","kind":"data","name":"Acme is a pro customer","data":{"store":"jsonfile","connection":"docs_url","path":"customers"},"expect":[{"subject":"rows","op":"match","value":{"name":"Acme","plan":"pro"}},{"subject":"rows","op":"count","value":1}]}
step_1() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

# step: R-1.2 Customer 1 is Acme
# plan: {"id":"R-1.2","kind":"data","name":"Customer 1 is Acme","data":{"store":"jsonfile","connection":"docs_url","key":"1","path":"customers"},"expect":[{"subject":"rows","op":"exists","where":{"name":"Acme"}}]}
step_2() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'R-1.1' 0 0 || exit 1
ps_run step_2 'R-1.2' 0 0 || exit 1
