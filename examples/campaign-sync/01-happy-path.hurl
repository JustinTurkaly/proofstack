# @scenario SC-1 covers=REQ-1
# Happy path: create, sync and check the partner
#
# A new campaign is pushed to the partner and shows up there as ACTIVE.

# @step SC-1.1
# Create a sync job
POST {{base_url}}/v1/campaign-syncs
Authorization: Bearer {{api_token}}
Content-Type: application/json
{
  "advertiser_id": "{{advertiser_id}}",
  "partner": "example-ads",
  "campaign": {
    "name": "Holiday Promo",
    "daily_budget_cents": 50000,
    "start_date": "2026-12-15"
  }
}
HTTP 202
[Captures]
job_id: jsonpath "$.job_id"
[Asserts]
jsonpath "$.state" == "QUEUED"
header "Location" exists

# @step SC-1.2
# Wait for the job to complete
GET {{base_url}}/v1/campaign-syncs/{{job_id}}
Authorization: Bearer {{api_token}}
[Options]
retry: 20
retry-interval: 500ms
HTTP 200
[Captures]
external_id: jsonpath "$.external_id"
[Asserts]
jsonpath "$.state" == "COMPLETED"

# @step SC-1.3 critical
# Check the campaign on the partner side
GET {{base_url}}/v1/partner-campaigns/{{external_id}}
Authorization: Bearer {{api_token}}
HTTP 200
[Asserts]
jsonpath "$.name" == "Holiday Promo"
jsonpath "$.daily_budget" == 500.0
jsonpath "$.status" == "ACTIVE"
