# Proven-only review

A reviewer's finding counts only when a command shows it. Each reviewer works in its own worktree and writes findings with the command, the output it gave and the output the PR's intent requires. `proofstack findings` reruns every finding, keeps the ones that still break, merges the ones that share a root cause, and drops remarks and findings that don't reproduce. Any kept finding blocks the merge. This plan checks a small price tool whose discount is added instead of taken off, with five findings from two reviewers, a clean review, and a findings file with mistakes in it.

## Requirements

- **REQ-1** The review skill shall start two or more reviewers, each in its own git worktree, and give each the PR's intent from its description and tickets.
- **REQ-2** If a finding has a command but not the output the intent requires, then the tool shall report it by path and exit 2.
- **REQ-3** When the tool reruns the findings, the tool shall keep each finding whose command still breaks the required output, and merge kept findings that share a root cause.
- **REQ-4** If a finding has no command, or its rerun gives the output the intent requires, then the tool shall leave it out with the reason.
- **REQ-5** When no finding is kept, the tool shall exit 0, so a review with no findings passes.
- **REQ-6** When any finding is kept, the tool shall exit 1 and write a PR comment that says the PR doesn't merge until the findings are fixed.
- **REQ-7** When a kept finding is a gap in the spec, the tool shall show the proposed EARS line and plan step, and report one whose line isn't EARS or whose step is missing.

## Scenarios

### SC-1 Findings that still break are kept and shared root causes merge

Covers: REQ-3, REQ-6

- Given five findings from two reviewers on a price tool that adds the discount
- When I rerun them
- Then the two findings with the same root cause come back as one, a gap in the spec is kept too, and the review exits 1

### SC-2 Remarks and findings that don't reproduce are left out

Covers: REQ-4

- Given the same five findings
- When I rerun them
- Then the remark with no command and the finding whose rerun gave the right total are left out, each with its reason

### SC-3 A gap in the spec comes with an EARS line and a plan step

Covers: REQ-7

- Given a finding that the spec says nothing about a discount bigger than the price
- When I rerun the findings
- Then it carries the proposed EARS line and the plan step that would test it

### SC-4 The PR comment says the merge waits

Covers: REQ-6

- When I rerun the findings and write the comment
- Then the comment says two findings reproduce and the PR doesn't merge until they're fixed

### SC-5 No kept finding is a passing review

Covers: REQ-4, REQ-5

- Given a finding that doesn't reproduce and a remark
- When I rerun them
- Then nothing is kept and the review exits 0

### SC-6 A finding without its proof is refused

Covers: REQ-2, REQ-7

- Given findings missing the required output, with a line that isn't EARS and a gap with no plan step
- When I rerun them
- Then each problem is reported by path and the tool exits 2

### SC-7 The skill runs separate reviewers and blocks the merge

Covers: REQ-1, REQ-6

- When I read the review skill
- Then it starts two or more reviewers in their own worktrees, gives them the intent, and blocks the merge while a finding is kept
