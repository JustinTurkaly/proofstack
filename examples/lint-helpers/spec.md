# Lint passes Playwright steps that call shared helpers

A Playwright plan step that calls a helper from a shared file reads back as native Playwright code. Lint should pass it, since the Playwright adapter claims native steps, and still report a step kind the adapter doesn't claim. The fixture here is the order form plan with one step rewritten to call a helper in `helpers.ts`.

## Requirements

- **REQ-1** When a Playwright plan step calls an imported helper function, the linter shall accept it as a native step and report no capability gap.
- **REQ-2** The linter shall still report a capability gap for a step whose kind the plan's adapter does not claim.
- **REQ-3** The examples shall include a plan whose steps call a helper from a shared file and that lints clean.

## Scenarios

### SC-1 A plan that calls a shared helper lints clean

Covers: REQ-1, REQ-3

- When I lint the fixture plan, whose step calls a helper from helpers.ts
- Then lint exits 0 with no errors
- When I read the fixture plan back
- Then the helper step is a native Playwright step

### SC-2 A kind the adapter doesn't claim still fails lint

Covers: REQ-2

- When I lint a Hurl plan full of HTTP steps against Playwright
- Then lint exits 1 and names kind http as the gap
