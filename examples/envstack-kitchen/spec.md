# Envstack's kitchen-sink stack and store conformance

Every store envstack can write to should behave the same way, and CI should catch the day one stops. The kitchen-sink stack runs one of each: Postgres, Redis, Pulsar, Aerospike and a WireMock mock, with two small Go services that use them all. Its surface check writes an order through one service and reads it back from every store through the other. This plan brings it up, puts each built-in store through insert, read back, schema and clear, then resets the stack and checks a store that is down. CI takes the stack down after the plan, and prints the report and each store's log tail if it fails.

## Requirements

- **REQ-1** The kitchen-sink stack shall run Postgres, Redis, Pulsar, Aerospike and a WireMock mock, each with a healthcheck, and two Go services that use them as host services.
- **REQ-2** When the kitchen-sink stack is up, the shop surface check shall write an order through one service and read it back the same from every store through the other.
- **REQ-3** When I insert into, describe or clear any built-in store, the envstack CLI shall return the record as the store kept it, the store's schema, or an empty store.
- **REQ-4** When I run envstack reset on the kitchen-sink stack, the envstack CLI shall put the stores back and find the stack healthy.
- **REQ-5** If a store's part is down, then the envstack CLI shall exit 1 naming the store and pointing to envstack health.

## Scenarios

### SC-1 One of every store, up and healthy

Covers: REQ-1, REQ-2

- When I run envstack up on the kitchen-sink stack
- Then Postgres, Redis, Pulsar, Aerospike and the mock are healthy, and an order written through one service reads back the same from every store through the other
- When I list the stores
- Then every kind is there

### SC-2 Every built-in store inserts, reads back, describes itself and clears

Covers: REQ-3

- When I insert an order row
- Then Postgres returns it with its default filled in
- When I clear the table and insert the same id again
- Then it goes in, since the first row is gone
- When I write a key and read the schema of its pattern
- Then the key is there with its type
- When I clear the pattern
- Then no key matches it
- When I write a record to an Aerospike set
- Then it is read back with its bins, a list and a map included, and its time to live
- When I read the set's schema
- Then it lists the bins with their types
- When I clear the set
- Then no record is left
- When a subscription exists and I publish two messages
- Then the topic's schema shows them waiting
- When I clear the topic
- Then nothing is left waiting on the subscription
- When I add a stub and clear the mock
- Then only the stub from its folder is left
- When I send an order through the writer's API
- Then it answers 200, and the reader finds it in every store

### SC-3 Reset, and a store that is down

Covers: REQ-4, REQ-5

- When I run envstack reset
- Then it exits 0 healthy and the round trip still works
- When Aerospike is stopped and I read a set's schema
- Then it exits 1 naming the store and pointing to envstack health
