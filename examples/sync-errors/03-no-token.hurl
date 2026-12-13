# @scenario SC-3 covers=REQ-3
# No token
#
# A call without a bearer token is refused with 401.

# @step SC-3.1
# Look up a job without a token
GET {{base_url}}/v1/campaign-syncs/job_does_not_exist
HTTP 401
[Asserts]
jsonpath "$.error.message" contains "missing bearer token"
