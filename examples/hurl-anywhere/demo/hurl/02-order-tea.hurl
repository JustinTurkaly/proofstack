# @scenario SC-2
# Order tea

# @step SC-2.1
# Order two cups of tea
POST {{base_url}}/orders
Authorization: Bearer {{api_token}}
Content-Type: application/json
{
  "item": "tea",
  "qty": 2
}
HTTP 201
[Asserts]
jsonpath "$.item" == "tea"

# @step SC-2.2
# Order without a token
POST {{base_url}}/orders
Content-Type: application/json
{
  "item": "tea",
  "qty": 2
}
HTTP 401
