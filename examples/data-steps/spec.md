# Data steps check every store after a test

A test that calls an API can prove what the call wrote to Postgres with a sql step. A data step does the same for the other stores, each in its own words: a Redis read, an Aerospike lookup or scan, a Pulsar topic read from its earliest message, and the requests WireMock received. It checks the records it finds as a sql step checks rows. This plan places an order through the kitchen-sink example's writer, which keeps it in every store, and reads it back from each one.

## Requirements

- **REQ-1** The Plan IR shall have a data step kind that names a store, a connection, the store's own read, where filters, expects, a retry and captures.
- **REQ-2** The proofstack CLI shall take a data step's address from a var or an environment variable that the step names, and never write the address in a plan, a run or a page.
- **REQ-3** The proofstack CLI shall read Redis keys, look up and scan Aerospike sets, read a Pulsar topic from its earliest message with a field match, and match the requests WireMock received.
- **REQ-4** If a plan's data step asks a store to write, then the proofstack CLI shall refuse the plan when it validates it.
- **REQ-5** The proofstack CLI shall give back what a data step read as records, checked with row_count, row and column as a sql step's rows are.
- **REQ-6** If a data step's key, set, namespace or topic is missing, then the step shall fail and say which.
- **REQ-7** The Run IR and the evidence page shall show each read, its store and the records it found, size-capped and masked, beside what was expected and what came back.

## Scenarios

### SC-1 An order placed through the API is in every store

Covers: REQ-1, REQ-2, REQ-3, REQ-5, REQ-7

- When the writer takes order 209 for a lamp
- Then a Redis GET and a Redis SCAN find it, an Aerospike lookup and scan find it, the orders topic holds a message keyed 209, and WireMock saw the writer ask for a rate
- And the Run IR records each read with its store and records, and no address

### SC-2 A data step that would write doesn't validate

Covers: REQ-4

- When a plan's data step asks Redis to DEL a key
- Then proofstack validate refuses it and names the reads a data step may send

### SC-3 A missing key, set, namespace or topic fails the step and says which

Covers: REQ-6

- When data steps read a Redis key, an Aerospike record, an Aerospike set, an Aerospike namespace and a Pulsar topic that don't exist
- Then each step fails, and its error names the key, set, namespace or topic

### SC-4 The evidence page shows what each read found

Covers: REQ-7

- When I open the evidence page for the order run
- Then each data step shows its store, the read in the store's words, the records found, and what was expected beside what came back
