#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Partner rate-limits us, then recovers
# plan: {"id":"SC-3","title":"Partner rate-limits us, then recovers","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Make the partner mock answer 429 twice
# plan: {"id":"SC-3.1","kind":"http","name":"Make the partner mock answer 429 twice","request":{"method":"POST","url":"{{base_url}}/v1/test/partner-mock/responses","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"},{"name":"Content-Type","value":"application/json"}],"body":{"json":{"partner":"acme-ads","responses":[429,429,200]}}},"expect":[{"subject":"status","op":"equals","value":201},{"subject":"json","path":"$.queued","op":"equals","value":3}]}
step_1() {
	ps_request 'POST' '{{base_url}}/v1/test/partner-mock/responses' \
		--header 'Authorization: Bearer {{api_token}}' \
		--header 'Content-Type: application/json' \
		--json '{"partner":"acme-ads","responses":[429,429,200]}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '201'
	ps_expect json '.queued' equals '3'
}

# step: SC-3.2 Create a sync job
# plan: {"id":"SC-3.2","kind":"http","name":"Create a sync job","request":{"method":"POST","url":"{{base_url}}/v1/campaign-syncs","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"},{"name":"Content-Type","value":"application/json"}],"body":{"json":{"advertiser_id":"{{advertiser_id}}","partner":"acme-ads","campaign":{"name":"Rate Limit Check","daily_budget_cents":10000}}}},"expect":[{"subject":"status","op":"equals","value":202}],"capture":[{"name":"job_id","subject":"json","path":"$.job_id"}]}
step_2() {
	ps_request 'POST' '{{base_url}}/v1/campaign-syncs' \
		--header 'Authorization: Bearer {{api_token}}' \
		--header 'Content-Type: application/json' \
		--json '{"advertiser_id":"{{advertiser_id}}","partner":"acme-ads","campaign":{"name":"Rate Limit Check","daily_budget_cents":10000}}'
	ps_capture 'job_id' json '.job_id'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '202'
}

# step: SC-3.3 Wait for it to complete after the retries
# plan: {"id":"SC-3.3","kind":"http","name":"Wait for it to complete after the retries","critical":true,"request":{"method":"GET","url":"{{base_url}}/v1/campaign-syncs/{{job_id}}","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"}]},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.state","op":"equals","value":"COMPLETED"},{"subject":"json","path":"$.partner_attempts","op":"equals","value":3}],"retry":{"count":10,"interval_ms":500}}
step_3() {
	ps_request 'GET' '{{base_url}}/v1/campaign-syncs/{{job_id}}' \
		--header 'Authorization: Bearer {{api_token}}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.state' equals '"COMPLETED"'
	ps_expect json '.partner_attempts' equals '3'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 10 500 || exit 1
