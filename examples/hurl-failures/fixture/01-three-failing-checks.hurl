# @scenario SC-1 Three checks that fail on purpose
# @step SC-1.1 Ask for a campaign without a token
GET http://localhost:8099/v1/partner-campaigns/missing
HTTP 401
[Asserts]
jsonpath "$.error[?(@.message)].message" includes "missing bearer token"
jsonpath "$.error.message" startsWith "token"
jsonpath "$.error.*" count == 2
