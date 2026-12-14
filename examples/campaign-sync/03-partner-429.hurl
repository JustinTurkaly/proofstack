# @scenario SC-3 covers=REQ-3
# Partner rate-limits us, then recovers

# @step SC-3.1
# Make the partner mock answer 429 twice
POST {{base_url}}/v1/test/partner-mock/responses
Authorization: Bearer {{api_token}}
Content-Type: application/json
{
  "partner": "acme-ads",
  "responses": [
    429,
    429,
    200
  ]
}
HTTP 201
[Asserts]
jsonpath "$.queued" == 3

# @step SC-3.2
# Create a sync job
POST {{base_url}}/v1/campaign-syncs
Authorization: Bearer {{api_token}}
Content-Type: application/json
{
  "advertiser_id": "{{advertiser_id}}",
  "partner": "acme-ads",
  "campaign": {
    "name": "Rate Limit Check",
    "daily_budget_cents": 10000
  }
}
HTTP 202
[Captures]
job_id: jsonpath "$.job_id"

# @step SC-3.3 critical
# Wait for it to complete after the retries
GET {{base_url}}/v1/campaign-syncs/{{job_id}}
Authorization: Bearer {{api_token}}
[Options]
retry: 10
retry-interval: 500ms
HTTP 200
[Asserts]
jsonpath "$.state" == "COMPLETED"
jsonpath "$.partner_attempts" == 3
