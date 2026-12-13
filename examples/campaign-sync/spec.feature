# The campaign-sync spec from spec.md, written as Gherkin. Each Rule is one
# requirement; proofstack reads both files into the same Spec IR.
Feature: Sync campaigns to a partner ad API

  Advertisers create campaigns in our product, and we push them to a partner's ad API.

  @REQ-1
  Rule: When a sync is requested for a valid campaign, the API shall push it to the partner as an ACTIVE campaign.

    @SC-1
    Scenario: Happy path: create, sync and check the partner
      Given an advertiser exists
      When I request a sync for a new campaign
      Then the job completes
      And the partner shows the campaign as ACTIVE

  @REQ-2
  Rule: If a sync is requested with a daily budget of zero or less, then the API shall reject it with 422 and name the field.

    @SC-2
    Scenario: Bad input is rejected
      When I request a sync with a negative budget
      Then I get 422 naming daily_budget_cents

  @REQ-3
  Rule: If the partner answers 429, then the API shall retry until the push succeeds.

    @SC-3
    Scenario: Partner rate-limits us, then recovers
      Given the partner will answer 429 twice
      When I request a sync
      Then the job completes after 3 partner attempts
