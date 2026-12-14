# Hurl failures read as Hurl reported them

A failed Hurl assert that Proofstack keeps as native code used to read `expected native native , got ...`, which says nothing about the check. Now the run summary and the evidence page show the assert as written, what Hurl expected and what came back. The fixture has three failing asserts against the example's mock API: an `includes` on a JSONPath filter, a `startsWith` and a `count`.

## Requirements

- **REQ-1** When a Hurl assert fails, the evidence page shall show the assert line as written, the predicate and the expected value as Hurl reported them.
- **REQ-2** If Proofstack can't render Hurl's expected value, then it shall show Hurl's own message unchanged rather than a placeholder.

## Scenarios

### SC-1 Failing asserts read as Hurl reported them

Covers: REQ-1

- When I run the fixture's three failing asserts
- Then the run fails and its summary shows each native assert as written with what Hurl expected, and never "native native"
- When I look at the evidence page
- Then it shows the includes, startsWith and count asserts with what Hurl expected

### SC-2 A message Proofstack can't shape stays as Hurl wrote it

Covers: REQ-1, REQ-2

- When I run the Hurl back end's failure message tests, including one whose message has no assert line
- Then they pass
