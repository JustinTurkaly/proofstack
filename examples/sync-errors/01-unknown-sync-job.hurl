# @scenario SC-1 covers=REQ-1
# Unknown sync job
#
# Looking up a job id that was never created answers 404.

# @step SC-1.1
# Look up a job that does not exist
GET {{base_url}}/v1/campaign-syncs/job_does_not_exist
Authorization: Bearer {{api_token}}
HTTP 404
[Asserts]
jsonpath "$.error.message" == "no such job"
