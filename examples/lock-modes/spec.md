# Lock modes for approved specs and plans

Once a person approves a spec and its plan, the team picks how far an agent may change them. `proofstack.lock.json` holds the repo's mode and the fingerprints of the approved files, with who approved them. In flexible mode, the default for day-to-day work, an agent may change specs and plans, and `proofstack lock check` lists every change by file and requirement for the PR comment. In strict mode, for production, the check fails when a PR adds, changes or removes them until a person approves the change. This plan checks it on a made-up library's loan rules.

## Requirements

- **REQ-1** Where the lock's mode is flexible, when a PR changes approved specs or plans, the tool shall pass and list each change by file and by requirement.
- **REQ-2** Where the lock's mode is strict, if a PR adds, changes or removes an approved spec or plan with no person's approval, then the tool shall fail the check and say so plainly.
- **REQ-3** When a person's approval of the changes is given, the strict check shall pass and name who approved.
- **REQ-4** The tool shall take the mode from the lock's overrides for the branch the PR merges into or the environment, the last match winning, and from the lock's own mode otherwise.
- **REQ-5** When the lock is read from the base branch, the tool shall judge the PR by the base branch's lock, and count a change to the lock file itself, or its removal, as a change to approve.
- **REQ-6** When a person approves files, the tool shall fingerprint each file and each requirement with who approved them and when, and refuse an approval with no name.
- **REQ-7** Where the base branch has a lock file, the CI check shall run on each PR with the base branch's checker, unless the PR edits the workflow, count only a person's approval of the PR's latest commit, and post its section on the PR.

## Scenarios

### SC-1 Flexible mode lists what moved

Covers: REQ-1, REQ-4

- Given the library's approved loan spec and plan, in a flexible lock
- When a feature branch changes the late fee and adds a requirement
- Then the check passes, and names REQ-2 as changed and REQ-3 as added

### SC-2 Strict mode fails until a person approves

Covers: REQ-2, REQ-3, REQ-4

- Given the same lock, whose overrides make release branches and production strict
- When a PR into a release branch changes the spec, or production removes the plan and adds a spec
- Then the check fails and says the PR changes approved specs or plans without a new approval, until a person's approval is given

### SC-3 A PR can't approve its own changes

Covers: REQ-5

- Given a release branch that changes the spec and re-approves it in its own lock file, or that only switches its lock to flexible
- When the check reads the lock from the base branch
- Then it still fails, and names the lock file as changed

### SC-4 A person's approval is fingerprinted

Covers: REQ-6

- When a person approves the changed spec
- Then the lock records the file's and each requirement's fingerprint and who approved it, and an approval with no name is refused

### SC-5 CI runs the check on each PR

Covers: REQ-7

- When I read the lock workflow
- Then it runs the base branch's checker on each PR, reads the PR only as files, counts approvals of the latest commit, and posts the result on the PR
