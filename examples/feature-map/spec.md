# Feature map

Requirements say what must be true; a feature map says how a user reaches each feature and what proves it works. A `features/` folder holds a README index and one Markdown file per user-facing feature, and each file lists the requirements and plans that cover it. `proofstack coverage --features DIR` reports the features that nothing tests yet, beside the requirement coverage. The features skill drafts the first map when a repo is onboarded. This plan checks a small ad app's map, where ad groups have no plan yet, and a map with mistakes in it.

## Requirements

- **REQ-1** When coverage runs with a features folder, the tool shall read each feature file that the folder's README.md links, with its sections Sub-features, How to get to it, Driving it and Gotchas.
- **REQ-2** The tool shall read the requirement ids and plans that each feature lists under Covered by.
- **REQ-3** When coverage runs with a features folder, the tool shall report each feature that names no requirement, names no plan, or whose plans don't test its requirements, beside the requirement coverage.
- **REQ-4** If a feature file lacks a section, a feature file isn't listed in README.md, or README.md links a missing file, then the tool shall report it by file, and by line where it has one, and exit 1.
- **REQ-5** The features skill shall tell an agent onboarding a repo to draft the top 3 to 5 features from routes, commands and docs.
- **REQ-6** The features and verify skills shall tell an agent to leave a journey failing when the seed data lacks what it needs, with the reason in that feature's Gotchas.

## Scenarios

### SC-1 One feature has no plan yet

Covers: REQ-1, REQ-2, REQ-3

- Given an app's map of sign-in, campaigns and ad groups, where ad groups name no plan
- When I check the map's coverage
- Then two of three features are covered, ad groups is the one gap, and sign-in's requirements point at the scenarios that test them

### SC-2 Features come beside the folder's own coverage

Covers: REQ-3

- When I check a test folder's coverage with the map
- Then the answer holds the folder's complete requirement coverage and the map's gap

### SC-3 Mistakes in the map are reported by file and line

Covers: REQ-4

- Given a map with a missing section, an unlisted file and a link to a missing file
- When I check its coverage
- Then each mistake is reported with its file, and line where it has one, and the check exits 1

### SC-4 The skills draft a map and keep failing journeys honest

Covers: REQ-5, REQ-6

- When I read the features and verify skills
- Then they say to draft the top 3 to 5 features and to record seed data gaps in Gotchas instead of weakening a journey
