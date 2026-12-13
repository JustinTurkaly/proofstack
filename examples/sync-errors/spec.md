# Clear errors for sync lookups

Support engineers look up sync jobs and partner campaigns by id when an advertiser asks what happened. They want a clear answer when an id is wrong or a call has no token, instead of a blank page.

## Requirements

- **REQ-1** If a sync job is requested by an id that does not exist, then the API shall answer 404 with an error message.
- **REQ-2** If a partner campaign is requested by an id that does not exist, then the API shall answer 404 with an error message.
- **REQ-3** If a request has no bearer token, then the API shall answer 401 and say the token is missing.

## Open questions

- Should a 404 also return a request id that support can quote?
