# Campaigns

## Sub-features
- Make a draft
- Launch it

## How to get to it (user point of view)
Sign in, pick an advertiser, press New campaign.

## Driving it
POST /api/campaigns, then POST /api/campaigns/{id}/launch.

## Gotchas
Launching needs an image on the campaign.

## Covered by
- Requirements: REQ-3, REQ-4
- Plans: plans/campaigns.json
