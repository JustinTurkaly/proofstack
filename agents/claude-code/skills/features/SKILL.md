---
name: features
description: Draft or update the repo's feature map (features/ folder, one file per user-facing feature) and check which features have no requirement or plan. Use when onboarding a repo to Proofstack, when someone asks what the app does from a user's side, or which features are untested.
allowed-tools: Bash(proofstack:*), Read, Write, Edit, Glob, Grep
---

# Features: map what users can do, then see what is untested

Requirements say what must be true. The feature map says how a user reaches each feature and what end state proves it works, so you can see which features have no plan yet.

## The folder

```
features/
  README.md        one line per feature, linking its file
  sign-in.md
  campaigns.md
```

Each feature file has these sections, in this order:

```markdown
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
- Plans: tests/e2e/campaigns
```

Plans are test folders or Plan IR files, relative to the folder that holds `features/`.

## Drafting a map (onboarding)

1. Find what a user can do: routes and handlers, CLI commands, UI pages and navigation, and the README and docs. Read; don't run anything that changes data.
2. Pick the top 3 to 5 features a user would name, not internal modules. Write one file each and list them in `features/README.md`.
3. Fill "How to get to it" from the user's side (what they open and press), and "Driving it" with the calls or commands a test would make.
4. Fill "Covered by" only with requirement ids and plans that exist. Leave it empty rather than guess.
5. Check it:

   ```sh
   proofstack coverage --features features --json
   ```

   It exits 1 while any feature names no requirement or plan, or its plans don't test its requirements. Report the uncovered features; don't invent coverage to make it pass.

6. Ask which look the evidence pages should have: `default` (dark), `light` (also prints cleanly) or `compact`, or their own CSS file. `proofstack style list` shows them. Save the answer for the whole repo, and tell them to commit `proofstack.config.json` so CI and teammates get the same pages:

   ```sh
   proofstack style use light --json
   ```

   If they don't care, leave it; the default needs no file. They can change it later with the same command, or edit the look with `proofstack style eject`.

## When seed data can't support a journey

If a feature's journey needs data the seed doesn't have (two advertisers for one user, an image on a campaign), let the journey fail and write why in that feature's Gotchas. Don't weaken the journey or its checks so it passes. Say in your report what seed data it needs.
