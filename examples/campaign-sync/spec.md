# Sync campaigns to a partner ad API

Advertisers create campaigns in our product, and we push them to a partner's ad API.

## Requirements

- **REQ-1** When a sync is requested for a valid campaign, the API shall push it to the partner as an ACTIVE campaign.
- **REQ-2** If a sync is requested with a daily budget of zero or less, then the API shall reject it with 422 and name the field.
- **REQ-3** If the partner answers 429, then the API shall retry until the push succeeds.

## Scenarios

### SC-1 Happy path: create, sync and check the partner

Covers: REQ-1

- Given an advertiser exists
- When I request a sync for a new campaign
- Then the job completes
- And the partner shows the campaign as ACTIVE

### SC-2 Bad input is rejected

Covers: REQ-2

- When I request a sync with a negative budget
- Then I get 422 naming daily_budget_cents

### SC-3 Partner rate-limits us, then recovers

Covers: REQ-3

- Given the partner will answer 429 twice
- When I request a sync
- Then the job completes after 3 partner attempts
