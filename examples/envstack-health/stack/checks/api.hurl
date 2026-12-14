# The api surface's Hurl check: envstack runs it with base_url set.
GET {{base_url}}/status
HTTP 200
[Asserts]
body contains "status 200"
