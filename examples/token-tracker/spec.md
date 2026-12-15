# Token tracker

Proofstack shows what each PR cost to build, not only whether it works. `proofstack usage collect` reads the agent's own session logs (the JSON Lines transcripts Claude Code keeps under `~/.claude/projects`) for a PR's branch: each model reply's token counts as the model API returned them, and the session time. It adds the PR's billable CI minutes from `scripts/actions-cost --pr N --json`. Nothing is estimated: a count the logs don't hold is named as unknown. This plan checks it against made-up logs for a small shop's price rounding ticket, HONEY-901: a build session, a review session in another folder, a second PR on the same ticket, an older ticket whose log lacks one count, and a session from another repo on the same branch name.

## Requirements

- **REQ-1** When an agent session works on a PR's branch, the tool shall record each model it used, its input, output and cache token counts, and the session time for that PR, from the session logs.
- **REQ-2** When a PR's usage spans several sessions or review passes, the tool shall total them per PR, count a reply written over several log lines or copied into a resumed session once, count only the time spent on the branch, and leave out lines from other branches and from folders outside the repo's checkouts or the folders asked for.
- **REQ-3** When usage is reported by ticket, the tool shall total every PR of that ticket.
- **REQ-4** If the logs hold no token count for a model call, or there are no logs for the branch, then the tool shall show only what was measured and name the rest as unknown, never an estimate.
- **REQ-5** When an evidence page is written with a usage file, the page shall show the PR's model usage beside its billable CI minutes and estimated cost.
- **REQ-6** When usage is reported per day or per project, the tool shall total the sessions by the day they started in the time zone asked for, or by project.
- **REQ-7** The verify skill shall have the agent collect its usage with the tool for the PR description's Agent usage section, and say nothing is estimated.

## Scenarios

### SC-1 A PR's sessions are totalled from the logs

Covers: REQ-1, REQ-2

- Given a build session and a review session on PR 41's branch, a reply logged over two lines, a line on main and a session in another repo
- When I collect PR 41's usage for the shop's folders, with its CI minutes
- Then it counts two sessions, four model calls and 30 minutes on the branch, totals each model's tokens, and adds 14 CI minutes

### SC-2 What isn't measured is named, not estimated

Covers: REQ-4

- Given a session whose log lacks one reply's token count, and a branch with no logs
- When I collect their usage
- Then the first shows only the counted tokens and names the missing one, and the second has no token count at all and says there were no logs

### SC-3 Usage totals by ticket, day and project

Covers: REQ-3, REQ-6

- Given usage files for HONEY-901's two PRs and HONEY-902's one
- When I report them by ticket, by day in Chicago time and by project
- Then HONEY-901 totals three sessions over both PRs, HONEY-902's tokens are marked as measured only, each day has its sessions, and the project totals all four

### SC-4 The evidence page shows what the PR cost

Covers: REQ-5

- Given PR 41's usage file with its CI minutes
- When I run a plan with it, and write a saved run's page with it
- Then both pages show the model usage, the tokens and the 14 CI minutes at their estimated cost

### SC-5 The verify skill collects usage for the PR description

Covers: REQ-7

- When I read the verify skill
- Then it runs proofstack usage collect for the Agent usage section and never estimates
