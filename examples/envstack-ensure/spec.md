# Envstack brings up the environment a plan requires

A plan can say what it needs: the services under test, modes that differ from the stack's defaults, and a dataset. proofstack run hands that requires block to envstack ensure before the first step, and runs the tests with the vars ensure prints. This plan is itself such a plan: CI runs it on a machine where nothing is up, with one proofstack run. Its scenarios check the notes example stack (an api, a prices service that can run as a WireMock mock, and Postgres), a scenario that needs other data, one that runs prices for real, a machine with no envstack, and an environment that never gets healthy.

## Requirements

- **REQ-1** The proofstack CLI shall accept an optional requires block on a plan and on each scenario, naming the stack, profile, services under test, modes, dataset and surfaces.
- **REQ-2** When envstack ensure runs with a requires block, the envstack CLI shall start the parts that aren't up in that shape, load the dataset or reset to it, and print the vars.
- **REQ-3** When proofstack run finds a requires block and envstack is on PATH, the proofstack CLI shall run envstack ensure before the first step and pass the vars it printed to the tests.
- **REQ-4** If envstack isn't on PATH, then the proofstack CLI shall say so once and run the tests as it does without a requires block.
- **REQ-5** If a required part or surface isn't healthy after ensure, then the proofstack CLI shall stop before the first step and print the health report.
- **REQ-6** Where scenarios change the plan's requires block, the proofstack CLI shall group them by environment and run envstack ensure once per group, in plan order.

## Scenarios

### SC-1 One command brings up what the plan requires

Covers: REQ-1, REQ-2, REQ-3

- When proofstack run starts this plan on a machine where nothing is up
- Then it asks envstack ensure for the plan's requires block first, and the api answers with the two notes of dataset two
- When I ask the api for its status
- Then prices answers as its mock, since only the api is under test
- When I run envstack ensure again with the same requires block
- Then it keeps the healthy instance, puts the data back to the reset point and prints the vars

### SC-2 A scenario that needs other data gets it loaded first

Covers: REQ-6

- When a scenario's requires block names dataset five
- Then the run ensures that environment before the scenario, and the api answers with five notes

### SC-3 A scenario that runs prices for real gets its own environment

Covers: REQ-6

- When a scenario's requires block runs prices real
- Then the api reports prices from the real service
- When I count the notes
- Then the stack's default dataset, two, is back, since this scenario names none

### SC-4 Without envstack the run goes on as before

Covers: REQ-4

- When a plan with a requires block runs on a machine with no envstack on PATH
- Then Proofstack says so once and runs its two scenarios as it always did

### SC-5 An environment that isn't healthy stops the run before its first step

Covers: REQ-5, REQ-6

- When the plan's environment comes up with prices failing
- Then proofstack run exits 1 with the health report, and no step ran
- When I take the broken instance down
- Then it stops
- When a plan's scenarios need two environments
- Then the run ensures each once, in plan order, and reports the scenarios in plan order
