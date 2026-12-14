# Sign-in

## Sub-features
- Sign in with email and password
- See only the advertisers your role allows

## How to get to it (user point of view)
Open the app; the sign-in page comes first.

## Driving it
POST /api/login with the seeded user, then GET /api/advertisers.

## Gotchas
The seed data has one advertiser per role; a journey that needs two advertisers for one user fails until seed data has them.

## Covered by
- Requirements: REQ-1, REQ-2
- Plans: plans/sign-in.json
