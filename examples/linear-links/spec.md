# CI adds plan and evidence links to Linear

After a PR's pages publish, the Cloudflare workflow adds each of the PR's own tickets' plan and evidence pages to that Linear ticket as links, with `tools/linear-links/linear-links.sh`. A rerun replaces the links that PR added before. Without a `LINEAR_API_KEY` secret it says so once and goes on, and a Linear error is a warning, never a failed build. The plan runs the script against a stand-in for Linear's API.

## Requirements

- **REQ-1** When pages for a ticket publish, the tool shall add the plan page and the evidence page to that Linear ticket as links.
- **REQ-2** The tool shall take the ticket from the plan folder's ticket field.
- **REQ-3** When a later run publishes new pages for the same ticket, the tool shall replace that PR's earlier links instead of adding more.
- **REQ-4** The tool shall read the Linear token from a CI secret.
- **REQ-7** The tool shall keep the Linear token out of Run IR, the pages and the logs.
- **REQ-5** If the Linear call fails, then the tool shall warn in the CI log and the PR comment.
- **REQ-8** If the Linear call fails, then the tool shall let the build go on.
- **REQ-6** Where no Linear token is set, the tool shall skip posting and say so once in the CI log.

## Scenarios

### SC-1 The PR's own ticket gets its plan and evidence links

Covers: REQ-1, REQ-2, REQ-4

- When the PR's pages publish for its own ticket and another ticket
- Then its own ticket gets the plan and evidence pages as links, with the key sent on every call

### SC-2 A rerun replaces this PR's links

Covers: REQ-3

- When the same PR publishes again
- Then the link it added before is removed, others are kept, and the new links are added

### SC-3 Other tickets are left alone

Covers: REQ-2

- When the only published plan is for another ticket
- Then no ticket is touched and the log says nothing matched

### SC-4 No key, no posting

Covers: REQ-6

- When no key is set
- Then it says once that it skipped, and nothing else

### SC-5 Linear being down is a warning

Covers: REQ-5, REQ-7, REQ-8

- When every Linear call fails
- Then it prints a warning for the workflow to show, exits 0, and the key appears nowhere
