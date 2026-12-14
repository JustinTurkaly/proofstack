#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Bad input is rejected
# plan: {"id":"SC-2","title":"Bad input is rejected","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Send a negative budget
# plan: {"id":"SC-2.1","kind":"http","name":"Send a negative budget","request":{"method":"POST","url":"{{base_url}}/v1/campaign-syncs","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"},{"name":"Content-Type","value":"application/json"}],"body":{"json":{"advertiser_id":"{{advertiser_id}}","partner":"example-ads","campaign":{"name":"Bad Budget","daily_budget_cents":-100}}}},"expect":[{"subject":"status","op":"equals","value":422},{"subject":"json","path":"$.error.field","op":"equals","value":"daily_budget_cents"},{"subject":"json","path":"$.error.message","op":"contains","value":"greater than 0"}]}
step_1() {
	ps_request 'POST' '{{base_url}}/v1/campaign-syncs' \
		--header 'Authorization: Bearer {{api_token}}' \
		--header 'Content-Type: application/json' \
		--json '{"advertiser_id":"{{advertiser_id}}","partner":"example-ads","campaign":{"name":"Bad Budget","daily_budget_cents":-100}}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '422'
	ps_expect json '.error.field' equals '"daily_budget_cents"'
	ps_expect json '.error.message' contains '"greater than 0"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
