# Pages project setup is safe to run twice

Before a deploy, the Cloudflare workflow makes sure the Pages project exists. The first Ad Tracer publish failed when two jobs tried to create the project at once. `tools/pages-project/ensure.sh` now reads the project first, creates it only when it is missing, and when a create loses to another job it reads the project again until it shows up. A project with other settings is reported and left alone. The plan runs the script against a stand-in for the Cloudflare API, so it makes no real projects.

## Requirements

- **REQ-1** When the publish step runs and the Pages project doesn't exist, the tool shall create it.
- **REQ-2** If creating the project fails because it already exists, then the tool shall treat the project as ready and go on publishing.
- **REQ-3** When several publish jobs for the same project start at once, the tool shall let every job publish its pages without failing.
- **REQ-4** If the project exists but its settings don't match what Proofstack expects, then the tool shall say which settings differ.
- **REQ-5** If the project exists, then the tool shall leave its settings as they are.

## Scenarios

### SC-1 A missing project is created

Covers: REQ-1

- When I run the setup against an account with no such project
- Then it creates the project with one create call

### SC-2 An existing project needs no create call

Covers: REQ-2, REQ-5

- When I run the setup against a project that exists with the expected settings
- Then it goes on with no create call and no warning

### SC-3 A create that loses to another job still goes on

Covers: REQ-2, REQ-3

- When the create fails because another job made the project a moment before
- Then the setup reads the project again and goes on
- When the project takes a few reads to show up
- Then the setup waits for it and goes on
- When two jobs run the setup against a new project at once
- Then both go on, and only one creates it

### SC-4 Other settings are reported, not changed

Covers: REQ-4, REQ-5

- When the project exists with another production branch
- Then the setup names the branch it found and the one it expected, and makes no change

### SC-5 A real failure still fails

Covers: REQ-1

- When the create fails for another reason
- Then the setup fails and says what failed, without the token
