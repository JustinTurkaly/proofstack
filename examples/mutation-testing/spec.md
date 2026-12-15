# Mutation testing

A passing test only proves a requirement if it would fail with the requirement's code broken. `proofstack mutate` makes small deliberate changes to that code, one at a time (a flipped comparison, the other operator, a number one higher), and runs the test folder again after each. A requirement whose linked tests never fail on any change is weakly proven, and the evidence page and the PR comment say so. This plan checks it on a made-up library's loan rules: the late fee tests check the exact fee, and the loan length test only checks that the command works.

## Requirements

- **REQ-1** When given the code a requirement covers, the tool shall change it one small step at a time, run the tests after each change and undo the change before the next.
- **REQ-2** If no test linked to a requirement fails on any change to its code, then the tool shall mark that requirement weakly proven and list the changes no test caught.
- **REQ-3** When a linked test fails on every change, the tool shall mark the requirement strongly proven.
- **REQ-4** Where --fail-weak is given, the tool shall exit 1 when a requirement is weakly proven.
- **REQ-5** When given a mutation result, the evidence page and the PR comment shall show how strongly each requirement is proven.
- **REQ-6** If no source file is given, or a requirement no test covers is named, then the tool shall refuse with exit 2 and say what to give.

## Scenarios

### SC-1 Exact tests are strong, loose ones weak

Covers: REQ-1, REQ-2, REQ-3

- Given the library's fee code, tested for the exact fee, and its loan code, tested only for working
- When the tool changes each file one step at a time
- Then REQ-1 is strong with 5 of 5 changes caught, REQ-2 weak with 0 of 3, and the files are as they were

### SC-2 A weak proof can fail the build

Covers: REQ-4

- Given the same code and tests
- When the tool runs with --fail-weak
- Then it exits 1

### SC-3 The page and the PR comment show it

Covers: REQ-5

- Given the mutation result
- When the run's evidence page is written with it, and the PR comment is written
- Then both say REQ-2 is only weakly proven and list what wasn't caught

### SC-4 Bad input is refused

Covers: REQ-6

- Given no source file, or a requirement no test covers
- When the tool runs
- Then it exits 2 and says what to give
