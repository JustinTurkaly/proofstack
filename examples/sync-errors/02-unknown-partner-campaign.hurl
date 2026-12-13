# @scenario SC-2 covers=REQ-2
# Unknown partner campaign
#
# Looking up a partner campaign id we never pushed answers 404.

# @step SC-2.1
# Look up a partner campaign that does not exist
GET {{base_url}}/v1/partner-campaigns/pc_does_not_exist
Authorization: Bearer {{api_token}}
HTTP 404
[Asserts]
jsonpath "$.error.message" == "no such campaign"
