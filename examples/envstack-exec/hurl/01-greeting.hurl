# @scenario SC-1 covers=REQ-1
# The hello stack greets through envstack exec
#
# base_url comes from envstack exec as PROOFSTACK_VAR_base_url.

# @step SC-1.1
# Read the greeting
GET {{base_url}}/greeting
HTTP 200
[Asserts]
body contains "hello from redis"
