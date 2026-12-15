# Each PR's pages on private GitHub Pages

Teams on GitHub Enterprise Cloud can keep a GitHub Pages site private, so only people who can read the repo can open it. `actions/github-pages` puts each pull request's plan and evidence pages on the repo's Pages site in a folder of their own and links them in a PR comment. It is off until one switch, the Actions variable `PROOFSTACK_GITHUB_PAGES`, says on. Set on an organization, that switch makes it the default for every repo, and a repo opts out by setting it to off. The plan runs `tools/github-pages/publish.sh` against a local git remote and a stand-in for the GitHub API, so it turns on no Pages site and touches no repo.

## Requirements

- **REQ-1** While the switch's value is anything other than on, true, yes or 1, the tool shall publish nothing.
- **REQ-2** When a pull request's pages are published, the tool shall put them in that PR's own folder on the Pages branch, replacing the folder's earlier pages.
- **REQ-3** When the pages are published, the tool shall give the PR folder's address for the PR comment.
- **REQ-4** When a pull request is closed or merged, the tool shall remove that PR's folder.
- **REQ-5** The tool shall keep no more PR folders than the keep limit, removing the oldest first and never the PR being published.
- **REQ-6** If the Pages branch already holds other pages, then the tool shall change only the PR folders and keep the branch's history.
- **REQ-7** When several pull requests publish at once, the tool shall keep every PR's pages.
- **REQ-8** If GitHub Pages isn't serving the branch yet, then the tool shall still push the pages and say how to turn Pages on.
- **REQ-9** The tool shall keep one Proofstack comment on the PR, updating it on each publish.
- **REQ-10** If an input is not a plain number or a folder inside the branch, then the tool shall stop without pushing.

## Scenarios

### SC-1 The switch turns it on, and anything else leaves it off

Covers: REQ-1

- When I give the switch on, ON, true, Yes, 1 or " on "
- Then each counts as on
- When I give it off, an empty value, false, no, 0 or maybe
- Then each counts as off

### SC-2 A PR's pages land in their own folder

Covers: REQ-2, REQ-3

- When I publish PR 7's pages to a repo with no Pages branch
- Then the branch is created with the pages in pr-7/, an index of PR folders, and the PR folder's address as the step's output
- When I publish PR 7 again with new pages, and then PR 8
- Then pr-7/ holds only the new pages, pr-8/ is there, and the branch is still one commit

### SC-3 Closed PRs lose their folders

Covers: REQ-4, REQ-5

- When PR 7 is no longer open and PR 9 publishes, and then PR 8 closes
- Then the folders of PR 7 and PR 8 are gone and PR 9's stays
- When four open PRs publish with a keep limit of two
- Then only the two newest folders stay, and the PR being published stays even when it is the oldest

### SC-4 Another site on the branch is left alone

Covers: REQ-6

- When the branch already holds a docs site and the pages go in a proofstack/ folder
- Then the docs and their history are unchanged and the link names the folder

### SC-5 PRs publishing at once all keep their pages

Covers: REQ-7

- When two PRs publish at the same moment
- Then every PR's folder is on the branch

### SC-6 Pages not turned on yet

Covers: REQ-8

- When the repo's Pages site isn't serving the branch
- Then the pages are still pushed, the run says how to turn Pages on, and no address is given

### SC-7 One comment, updated

Covers: REQ-9

- When a PR has no Proofstack Pages comment
- Then one is added
- When it has one
- Then that one is updated and no second is added

### SC-8 Bad input pushes nothing

Covers: REQ-10

- When the PR number, keep limit or folder is wrong, or the site folder is missing
- Then the tool stops and the remote is untouched
- When the list of open PRs can't be read
- Then the tool says so and removes no folder for being closed
