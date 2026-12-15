# One set of checks for sql and data steps

A sql step reads Postgres and a data step reads the other stores, and both give back rows. This plan checks those rows the same way in both: match (some row holds these fields), exists, absent and count, each narrowed by a where. A step can also wait for data that lands a moment after the request, reading again until it passes or its time runs out. It places orders through the kitchen-sink example's writer, one written at once and one written a few seconds later, and checks Postgres and the orders topic in Pulsar.

## Requirements

- **REQ-1** When a sql or data step has a match check, the proofstack CLI shall pass when some row holds every expected field, and otherwise fail with the closest row's differences, field by field.
- **REQ-2** The proofstack CLI shall check exists, absent and count on the rows of any sql or data step, narrowed by a where on their fields.
- **REQ-3** Where a sql or data step sets eventually, the proofstack CLI shall read again until the step passes or the time runs out, and record how long it waited and the last rows it saw.
- **REQ-4** When a rows check fails, the evidence page shall show the read, the rows, and what was expected beside what came back.
- **REQ-5** If a plan's rows check or eventually is malformed, then the proofstack CLI shall refuse the plan when it validates it.

## Scenarios

### SC-1 Orders written now and later pass the same checks in Postgres and Pulsar

Covers: REQ-1, REQ-2, REQ-3

- When the writer takes order 210 at once and order 211 a few seconds later
- Then the orders table holds both, matched field by field, and the check on order 211 passes only after waiting
- And the orders topic has a message keyed 211, none keyed 999, and one matching order 210

### SC-2 Failing checks say what differed

Covers: REQ-1, REQ-2, REQ-3

- When checks ask for the wrong item, expect no message for an order that has one, and wait for an order that never comes
- Then each fails, naming the field that differed, the message it found, and how long it waited

### SC-3 Malformed checks don't validate

Covers: REQ-5

- When a plan has a rows check with an unknown operator, a match with no fields, and a step that sets both retry and eventually
- Then proofstack validate refuses it and names each problem

### SC-4 The evidence page shows the checks and the wait

Covers: REQ-3, REQ-4

- When the orders run is done
- Then its evidence page shows the rows checks and how long the step waited, and the stack goes down
