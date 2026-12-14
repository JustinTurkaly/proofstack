# The curl back end keeps cookies within a scenario

Hurl carries cookies from one request to the next within a file. The curl back end now does the same within a scenario, so a plan read from Hurl keeps its session cookie when it runs through curl.

## Requirements

- **REQ-1** While a scenario runs, the curl runtime shall keep a cookie jar and send cookies that earlier steps in the same scenario received, as Hurl does within a file.
- **REQ-2** Each scenario shall start with an empty jar.
- **REQ-3** The conformance suite shall cover cookies carried between steps, so a back end that drops them fails.

## Scenarios

### SC-1 The conformance suite holds curl and Hurl to cookies

Covers: REQ-1, REQ-3

- When I run the conformance suite for curl
- Then the cookie scenario passes
- When I run the conformance suite for Hurl
- Then the cookie scenario passes there too

### SC-2 Each scenario starts with an empty jar

Covers: REQ-1, REQ-2

- When I run the curl back end's cookie test, where a second scenario calls the signed-in page without signing in
- Then the first scenario's cookie works and the second scenario gets no cookie
