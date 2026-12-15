# Follow a request through the services it reaches

Replay phase 1 records the Go code one service ran for a request. Phase 2 follows the same request on: through a message on Pulsar into a consumer, and on to any service it calls. Each hop is linked by its W3C trace ID, so the evidence page and `proofstack replay show` can step from the HTTP handler into the consumer that picked the message up. This plan tests that on a small tea shop, `examples/chaindemo`: an orders service that puts each order on a Pulsar topic, and a kitchen that reads it and posts the order back as ready.

## Requirements

- **REQ-1** When a run is given `--replay-entry SERVICE=REGEX` for a recorded service, the run shall record each call of a matching function in that service, such as a message handler, as a request of kind message.
- **REQ-2** When the run records a message, the recording shall keep the message's topic and its traceparent property, and no other part of the message beyond the values in scope.
- **REQ-3** When a recorded HTTP request carries a traceparent header, or the handler starts one in a variable named traceparent, the recording shall keep its trace ID.
- **REQ-4** When recordings from one run share a trace ID, the Run IR shall link them to the step as a chain of hops in time order.
- **REQ-5** When `proofstack replay show DIR STEP` runs on a step with a chain, the CLI shall list the hops.
- **REQ-6** When `proofstack replay show` is given `--hop N`, the CLI shall show the code of that hop.
- **REQ-7** When a step has a chain, the evidence page shall show one lane per hop, with Next going on from a hop's last step into the next hop.
- **REQ-8** If `--replay-entry` names a pattern that matches no function, or `--hop` names a hop the chain doesn't have, then the CLI shall refuse it with an error.

## Scenarios

### SC-1 Record an order through the kitchen

Covers: REQ-1, REQ-3, REQ-4

- Given the orders service and the kitchen run under Delve, with Pulsar
- When I run the tea shop plan with replay on both and the kitchen's handler as an entry
- Then the run passes and the files are valid
- And the order step links to a chain whose first hop is the order request on orders
- And its second hop is the kitchen's handler, called for the message

### SC-2 Keep only the topic and trace from a message

Covers: REQ-2, REQ-3

- When I read the kitchen's recording
- Then the message request names the topic and the trace ID of the order

### SC-3 Read each hop from the command line

Covers: REQ-5, REQ-6

- When I ask for the order step's code
- Then I see the list of hops
- When I ask for hop 2
- Then I see the kitchen's code, down to how long the tea steeps

### SC-4 The evidence page has a lane per hop

Covers: REQ-7

- When I look at the evidence page
- Then the order step's replay holds the hops of the chain, and the viewer draws a lane for each

### SC-5 Refuse what can't be followed

Covers: REQ-8

- When I ask for a hop the chain doesn't have
- Then I'm told which hops there are
- When I give an entry pattern that matches nothing
- Then the run is refused
