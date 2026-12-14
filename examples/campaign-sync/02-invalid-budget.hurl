# @scenario SC-2 covers=REQ-2
# Bad input is rejected

# @step SC-2.1
# Send a negative budget
POST {{base_url}}/v1/campaign-syncs
Authorization: Bearer {{api_token}}
Content-Type: application/json
{
  "advertiser_id": "{{advertiser_id}}",
  "partner": "example-ads",
  "campaign": {
    "name": "Bad Budget",
    "daily_budget_cents": -100
  }
}
HTTP 422
[Asserts]
jsonpath "$.error.field" == "daily_budget_cents"
jsonpath "$.error.message" contains "greater than 0"
