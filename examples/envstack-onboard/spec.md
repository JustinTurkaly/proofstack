# Onboard a repo to Envstack with the stack-onboard skill

The repo's Claude Code plugin gets a stack-onboard skill (HONEY-220). It takes a repo with no Envstack setup to a healthy stack on a branch, drafting the stack file with `envstack init`, and hands it over in a pull request. This plan reads the skill, checks its commands against the CLI, and onboards a copy of a small repo that has no compose file, from init to a healthy stack and back down.

## Requirements

- **REQ-1** The Claude Code plugin shall ship a stack-onboard skill whose envstack commands and flags the CLI has, and which may also use git and gh for its branch and pull request.
- **REQ-2** When the skill onboards a repo, the skill shall start with envstack doctor, draft the stack file with envstack init, lint it, dry-run up and then run up.
- **REQ-3** While the stack isn't healthy, the skill shall fix the first failure in Envstack's own files only, stop after 8 tries, and stop at once when the fix belongs in the repo's code, its own compose file or a variable only a person can set.
- **REQ-4** When the stack is healthy, the skill shall add a surface per public surface, a profile per service under test and starter factories.
- **REQ-5** The skill shall write an Envstack and Proofstack section in CLAUDE.md and follow it once on one plan, showing the evidence page survives the stack going down.
- **REQ-6** The skill shall never commit to the default branch, never write a secret value into a file, and open a pull request that is a draft when it stopped at the cap.
- **REQ-7** When a repo has no compose file, the envstack init command shall write one together with a stack file that comes up healthy.

## Scenarios

### SC-1 The plugin ships stack-onboard

Covers: REQ-1

- When I read the skill's front matter and the plugin file
- Then the skill is named stack-onboard and allows envstack and git commands
- And the plugin file names it, and the stack skills test, which checks every envstack command and flag in the skill against the CLI, passes

### SC-2 The skill drafts with init and fixes only Envstack files

Covers: REQ-2, REQ-3

- When I read the skill's draft and fix steps
- Then they name doctor, init, lint, a dry run and up, the 8-try cap, and both reasons to stop at once

### SC-3 The skill finishes the stack and hands it over safely

Covers: REQ-4, REQ-5, REQ-6

- When I read the skill's finish, CLAUDE.md and pull request steps
- Then each rule is there: surfaces, profiles, factories, the CLAUDE.md section followed once, evidence kept, no default branch, no secret values and a draft pull request after the cap

### SC-4 A repo with no compose file reaches a healthy stack

Covers: REQ-7

- Given a copy of the notes repo, which has no compose file
- When I draft its stack with envstack init, bring it up, check health and take it down
- Then init writes compose.yaml and envstack.yaml with no lint errors
- And the stack comes up healthy, health agrees, and down stops it
