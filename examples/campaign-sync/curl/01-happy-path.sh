#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Happy path: create, sync and check the partner
# plan: {"id":"SC-1","title":"Happy path: create, sync and check the partner","summary":"A new campaign is pushed to the partner and shows up there as ACTIVE.","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Create a sync job
# plan: {"id":"SC-1.1","kind":"http","name":"Create a sync job","request":{"method":"POST","url":"{{base_url}}/v1/campaign-syncs","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"},{"name":"Content-Type","value":"application/json"}],"body":{"json":{"advertiser_id":"{{advertiser_id}}","partner":"example-ads","campaign":{"name":"Holiday Promo","daily_budget_cents":50000,"start_date":"2026-12-15"}}}},"expect":[{"subject":"status","op":"equals","value":202},{"subject":"json","path":"$.state","op":"equals","value":"QUEUED"},{"subject":"header","name":"Location","op":"exists"}],"capture":[{"name":"job_id","subject":"json","path":"$.job_id"}]}
step_1() {
	ps_request 'POST' '{{base_url}}/v1/campaign-syncs' \
		--header 'Authorization: Bearer {{api_token}}' \
		--header 'Content-Type: application/json' \
		--json '{"advertiser_id":"{{advertiser_id}}","partner":"example-ads","campaign":{"name":"Holiday Promo","daily_budget_cents":50000,"start_date":"2026-12-15"}}'
	ps_capture 'job_id' json '.job_id'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '202'
	ps_expect json '.state' equals '"QUEUED"'
	ps_expect header 'Location' exists
}

# step: SC-1.2 Wait for the job to complete
# plan: {"id":"SC-1.2","kind":"http","name":"Wait for the job to complete","request":{"method":"GET","url":"{{base_url}}/v1/campaign-syncs/{{job_id}}","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"}]},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.state","op":"equals","value":"COMPLETED"}],"capture":[{"name":"external_id","subject":"json","path":"$.external_id"}],"retry":{"count":20,"interval_ms":500}}
step_2() {
	ps_request 'GET' '{{base_url}}/v1/campaign-syncs/{{job_id}}' \
		--header 'Authorization: Bearer {{api_token}}'
	ps_capture 'external_id' json '.external_id'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.state' equals '"COMPLETED"'
}

# step: SC-1.3 Check the campaign on the partner side
# plan: {"id":"SC-1.3","kind":"http","name":"Check the campaign on the partner side","critical":true,"request":{"method":"GET","url":"{{base_url}}/v1/partner-campaigns/{{external_id}}","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"}]},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.name","op":"equals","value":"Holiday Promo"},{"subject":"json","path":"$.daily_budget","op":"equals","value":500.0},{"subject":"json","path":"$.status","op":"equals","value":"ACTIVE"}]}
step_3() {
	ps_request 'GET' '{{base_url}}/v1/partner-campaigns/{{external_id}}' \
		--header 'Authorization: Bearer {{api_token}}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.name' equals '"Holiday Promo"'
	ps_expect json '.daily_budget' equals '500.0'
	ps_expect json '.status' equals '"ACTIVE"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 20 500 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
