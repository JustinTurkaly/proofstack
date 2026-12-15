# Run Hurl plans without installing Hurl

A Hurl plan used to run only where Hurl was installed, so a wrong check showed up only in CI. Now `proofstack run` finds a Hurl itself: the one on the PATH, else the pinned version (the one CI installs) fetched into a cache and checked against a SHA-256 pinned in Proofstack, else the pinned Hurl image under Docker. `PROOFSTACK_HURL_SKIP` leaves ways out, such as `fetch` on a machine that mustn't download. This plan tests each way on a small demo suite against the replay demo's order service.

## Requirements

- **REQ-1** When `proofstack run` targets a Hurl plan and no Hurl is on the PATH, the CLI shall run the plan with the pinned Hurl version, fetched and cached by Proofstack.
- **REQ-2** The CLI shall check a fetched Hurl archive against the SHA-256 pinned in Proofstack before it unpacks or runs it.
- **REQ-3** Where Docker is available and fetching is left out, the CLI shall run Hurl from the pinned container image.
- **REQ-4** When the Hurl on the PATH is not the pinned version, the CLI shall warn, naming both versions.
- **REQ-5** The CLI shall write the same Run IR from a fetched, a container and a local Hurl run of the same plan, apart from times.
- **REQ-6** If no way of running Hurl works, then the CLI shall stop with exit code 3 and a message that names each way it tried and how to fix it.

## Scenarios

### SC-1 Run with a fetched Hurl

Covers: REQ-1, REQ-2

- Given an empty cache and no Hurl on the PATH for Proofstack
- When I run the demo suite
- Then it passes
- And the cache holds Hurl with the pinned archive's SHA-256
- And the cached Hurl is the pinned version

### SC-2 Run Hurl from its container image

Covers: REQ-3

- Given fetching is left out and Docker is available
- When I run the demo suite
- Then it passes

### SC-3 Same Run IR whichever way

Covers: REQ-5

- When I run the demo suite with the local Hurl too
- Then the fetched, container and local runs wrote the same Run IR, apart from times

### SC-4 Warn about another local version

Covers: REQ-4

- Given the Hurl on the PATH says it is 7.1.0
- When I run the demo suite
- Then it passes, with a warning that names 7.1.0 and the pinned version

### SC-5 Say what was tried when nothing works

Covers: REQ-6

- Given every way is left out
- When I run the demo suite
- Then the run stops with exit code 3
- And the message names each way and why it didn't run, and the fix names each way to make one work
