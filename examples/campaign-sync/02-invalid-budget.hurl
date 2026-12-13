# Bad input is rejected

# Send a negative budget
POST {{base_url}}/v1/campaign-syncs
Authorization: Bearer {{api_token}}
Content-Type: application/json
{
  "advertiser_id": "{{advertiser_id}}",
  "partner": "pinterest",
  "campaign": {
    "name": "Bad Budget",
    "daily_budget_cents": -100
  }
}
HTTP 422
[Asserts]
jsonpath "$.error.field" == "daily_budget_cents"
jsonpath "$.error.message" contains "greater than 0"
