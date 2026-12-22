# App steps: a native app's screens, proven from its own UI tests

A browser test can't open a Mac or iPhone app. Its own UI tests can, but they run only on a Mac, and Xcode keeps what they found in a bundle that only a Mac can open. An app step is a step of such a test. The test, in Swift, says which step it is on and what it sees. The Mac saves the results as plain files, and Proofstack holds them to the plan on any machine. `app/` is a tiny Mac app with its tests. `fixtures/` holds two saved results.

## Requirements

- **REQ-1** When given a UI test's saved results, the proofstack CLI shall turn each test into a scenario and each step the test recorded into a step of the plan, matched by id.
- **REQ-2** When a step recorded what the app showed, the proofstack CLI shall hold it to the plan's expected value, whether or not Xcode passed the test, and the evidence page shall show both.
- **REQ-3** When a UI test assertion fails, the evidence page shall show what was expected beside what the app showed.
- **REQ-4** When a test saved pictures or a recording, the evidence page shall show the pictures on the step that took them and the recording on its scenario.
- **REQ-5** If a planned scenario or step has no result, then the proofstack CLI shall report it as not run rather than passed.
- **REQ-6** The proofstack CLI shall read saved results on Linux, with no Mac.
- **REQ-7** If the results are missing, or are from another commit than the one being proven, then the proofstack CLI shall refuse the run and say what to do.
- **REQ-8** If an app step is malformed, then the proofstack CLI shall refuse the plan when it validates it.

## Scenarios

### SC-1 Saved results become evidence

Covers: REQ-1, REQ-2, REQ-4, REQ-6

- Given the results of two UI tests that passed on a Mac
- When Proofstack reads them on Linux
- Then all five planned steps pass, with what the app showed, a picture for each step and a recording

### SC-2 What didn't go to plan shows

Covers: REQ-2, REQ-3, REQ-5

- Given results where the app missed a press, a test stopped on an assertion, and another test never ran
- When Proofstack reads them
- Then the page shows 3 expected and 2 shown, though Xcode was happy with that step
- And it shows the assertion's two values, and the test that never ran as not run

### SC-3 A run it can't vouch for is refused

Covers: REQ-7

- When there are no results, or they are from another commit
- Then the run is refused and says what to do

### SC-4 The folder a Mac needs, and a plan with mistakes

Covers: REQ-1, REQ-8

- When the app's plan is emitted
- Then the folder holds the plan, the Swift helper and the script that saves the results
- And a plan whose steps have mistakes doesn't validate
