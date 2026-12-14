---
name: review
description: Review a PR by trying to break it, and keep only findings a command reproduces. Use when someone asks for a review of a PR, a separate review before merging, or whether a PR is safe to merge.
allowed-tools: Bash(proofstack:*), Bash(git worktree:*), Bash(git fetch:*), Bash(gh api:*), Read, Write, Glob, Grep, Task
---

# Review: try to break the PR, keep only what you can prove

A review finding counts only when it comes with the command that shows it and the output the PR's intent requires. Style, naming and "could break later" remarks with no run are left out. No findings is a valid result.

1. **Read the intent.** Take what the PR is for from its description and the tickets it links (their EARS requirements, if any). Write it in one or two sentences. The reviewers break the PR against this, not against taste.

2. **Start two or more reviewers, each in its own worktree,** so they can't see or disturb each other's work:

   ```bash
   git fetch origin pull/<N>/head:review-<N>
   git worktree add ../review-<N>-1 review-<N>
   git worktree add ../review-<N>-2 review-<N>
   ```

   Give each reviewer (a separate agent, started with the Task tool) the diff, the intent, its worktree, and these rules:
   - Try to break the PR: run its tests and plans, feed it edge cases, read the diff for paths the tests skip.
   - Report a finding only with the exact command you ran, the output it printed, and the output the intent requires, as a failing test, a repro script, or a Proofstack plan. A command that passes is not a finding.
   - Where the intent needs something no requirement says, report a `missing-requirement` with the EARS line that would add it and a Plan IR step that would test it.
   - Name the root cause in one line, so findings from different reviewers can be merged.
   - Write the findings to `findings-<reviewer>.json` in the format below, and nothing else.

3. **Merge the reviewers' files** into one `findings.json` (concatenate their `findings` lists; keep each id unique, such as `R1-F1`).

4. **Rerun every finding** from the PR's own checkout. This keeps the findings whose command still breaks what the intent requires, merges the ones that share a root cause, drops remarks and findings that don't reproduce, and writes the PR comment:

   ```sh
   proofstack findings --dir . --markdown review.md --json findings.json
   ```

   Exit code 1 means at least one finding was kept; 0 means none was; 2 means the file has problems (the answer says which, with a fix).

5. **Post the comment** on the PR, updating the earlier one if there is one (it starts with `<!-- proofstack-review -->`):

   ```bash
   gh api repos/<owner>/<repo>/issues/<N>/comments -F body=@review.md
   ```

6. **Block the merge while any kept finding is open.** The review passes only when a rerun on the PR's latest commit keeps nothing. After a fix is pushed, run step 4 again with the same `findings.json` and update the comment.

7. Remove the worktrees: `git worktree remove ../review-<N>-1` (and the others).

## The findings file

```json
{
  "schema": "proofstack.findings/v1",
  "pr": "owner/repo#12",
  "intent": "The price tool prints the price less the discount (REQ-1).",
  "findings": [
    {"id": "R1-F1", "reviewer": "reviewer-1", "title": "A 10 discount on 100 prints 110",
     "root_cause": "price.sh adds the discount instead of subtracting it",
     "command": "sh app/price.sh 100 10",
     "want": {"exit_code": 0, "output_contains": ["total: 90"]},
     "printed": "total: 110"},
    {"id": "R1-F2", "reviewer": "reviewer-1", "kind": "missing-requirement",
     "title": "Nothing says what a discount bigger than the price does",
     "command": "grep -q 'more than the price' spec.md", "want": {"exit_code": 0},
     "ears": "If the discount is more than the price, then the price tool shall print total: 0.",
     "plan_step": {"id": "SC-2.1", "kind": "cli", "name": "Take 20 off 10",
       "cli": {"command": "sh", "args": ["app/price.sh", "10", "20"]},
       "expect": [{"subject": "stdout", "op": "contains", "value": "total: 0"}]}}
  ]
}
```

- `want` is the output the intent requires: `exit_code`, `output_contains` and `output_lacks` (stdout and stderr together). The finding reproduces when the rerun breaks any of them.
- A command must finish within a minute (`--timeout` changes it); one that hangs is kept as a failure, so a repro should end unless the hang is the bug.
- The proposed EARS line and plan step of a missing requirement go in the comment for the PR's author to add to the spec and plan.
