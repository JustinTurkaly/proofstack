# Shared setup steps for plans

Every Ad Tracer scenario repeats the same setup: make an advertiser, add an image, make a draft, fill it in, submit it. A plan can now define named setup blocks once, under `blocks`, and a scenario lists the ones it needs under `setup`. A block takes params (`{{param.NAME}}`) and can run other blocks first. `proofstack emit` writes each block's steps into every scenario that uses it, so the files run with the back end alone, and the evidence page shows them under the block's title. `proofstack lint PLAN.json` reports a missing block, or one that runs itself, with its file and line. This plan uses a setup block of its own to write the fixtures' tests.

## Requirements

- **REQ-1** The tool shall support named setup blocks, defined once per plan, made of ordinary plan steps.
- **REQ-2** When a scenario uses a setup block, the tool shall run the block's steps before the scenario's own steps, with the block's captures available to them.
- **REQ-3** The tool shall let a setup block take parameters, such as a name or a budget.
- **REQ-4** The tool shall let one setup block use another.
- **REQ-5** When a scenario uses a setup block, the tool shall emit the block's steps into the back end's files, so the files still run with the back end alone.
- **REQ-6** When the evidence page shows a scenario, the tool shall show its setup steps grouped under the block's name.
- **REQ-7** When the evidence page shows a setup block's steps, the tool shall show them collapsed by default.
- **REQ-8** If a step in a setup block fails, then the evidence page shall show that block's steps open.
- **REQ-9** If a setup block is missing or uses itself, then lint shall report it with the file and line.

## Scenarios

### SC-1 Two scenarios share a block, and the files run alone

Covers: REQ-1, REQ-5

- Given a plan whose two scenarios use the same workspace block
- When I write its tests as curl scripts
- Then each script holds the block's steps and runs with bash alone

### SC-2 Setup runs first, and the scenario reads what it saved

Covers: REQ-2

- When I run the workspace tests
- Then the block's steps run before the scenario's own steps
- And the scenario's own steps read the account and tier that setup saved

### SC-3 Params reach the block and the block inside it

Covers: REQ-3, REQ-4

- Given a workspace block that runs an account block with its owner's name
- When I write the tests for two owners, one with a tier and one without
- Then the inner block gets each owner's name, the given tier is used, and the default fills the other

### SC-4 The evidence page groups setup steps

Covers: REQ-6, REQ-7, REQ-8

- When the workspace tests pass
- Then the evidence page shows each scenario's setup closed, under the block's title
- When a setup step fails
- Then the evidence page shows that setup open

### SC-5 Lint finds a missing block and a block that runs itself

Covers: REQ-9

- When I lint a plan that names a block that isn't there
- Then lint fails and names the file and line
- When I lint a plan whose block runs itself
- Then lint fails and names the file and line
