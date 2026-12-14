# A seed step makes the data a plan needs through Envstack

A seed step asks Envstack to make records from a factory, or load a dataset, in the instance the tests run on, and hands the made records' fields to the steps after it. This plan runs on the notes example stack: it seeds notes, finds them through the api and in Postgres, and checks what happens when a seed fails and when envstack isn't there.

## Requirements

- **REQ-1** The proofstack CLI shall accept a seed step that names an Envstack factory, with traits, a count, field values and a name for its vars, or a dataset.
- **REQ-2** When proofstack run reaches a seed step, the proofstack CLI shall run envstack data make or data load on the run's stack and instance, and pass each made record's fields to later steps as variables.
- **REQ-3** Where requirements mention stored data, the plan skill shall propose seed steps, followed by sql checks of the rows.
- **REQ-4** If a seed step fails, then the proofstack CLI shall fail the step and show the factory or dataset, what was asked for, and Envstack's error and fix.
- **REQ-5** If a plan has seed steps and envstack isn't on PATH, then the proofstack CLI shall stop before the first step and say how to fix it.

## Scenarios

### SC-1 A seed step makes a note the next steps use

Covers: REQ-1, REQ-2

- When the plan seeds one note titled Seeded by Proofstack
- Then Envstack makes it in the instance the run's requires block brought up
- When I count the notes
- Then the api finds three: dataset two's and the seeded one
- When I look up the seeded note's id in the notes table
- Then its row holds the title the seed step set

### SC-2 A seed step can make several notes at once

Covers: REQ-1, REQ-2

- When the plan seeds two notes as pair
- Then each note's fields come back numbered, the first also without a number
- When I look up both ids
- Then both rows are there, and the unnumbered id is the first one
- When I count the notes
- Then the api finds five

### SC-3 A seed that fails shows Envstack's own error

Covers: REQ-4

- When a plan seeds from a factory the stack doesn't have
- Then the seed step fails with the command, the factory and Envstack's error and fix, and no later step runs

### SC-4 Without envstack a plan with seed steps stops before its first step

Covers: REQ-5

- When a plan with a seed step runs on a machine with no envstack on PATH
- Then proofstack run exits 3 with how to fix it, and no step ran

### SC-5 The plan skill proposes seed steps for stored data

Covers: REQ-3

- When an agent plans tests for requirements that mention stored data
- Then the plan skill tells it to seed the data first and check the rows with a sql step after
