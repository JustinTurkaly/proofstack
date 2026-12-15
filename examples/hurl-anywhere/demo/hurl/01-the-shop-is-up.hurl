# @scenario SC-1
# The shop is up

# @step SC-1.1
# Ask for the shop's health
GET {{base_url}}/healthz
HTTP 200
[Asserts]
body contains "ok"
