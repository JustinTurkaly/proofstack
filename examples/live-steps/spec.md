# Live connection steps: who heard what, and in what order

An API test can prove that a message was stored, but not that the people in the room were told. A live step connects named WebSocket clients, sends messages, and checks what each client heard. Clients stay connected between steps, so an HTTP step can post a message and the next live step can check who got it. This plan runs against a small chat server that speaks plain JSON and Phoenix channels.

## Requirements

- **REQ-1** When a live step runs, the proofstack CLI shall open, join, send, leave, close and drop each named client's connection in the order the step lists, and keep open clients connected for the scenario's later steps.
- **REQ-2** When a live step has checks, the proofstack CLI shall check the messages each client sent and received, by client, connection, topic, event and payload field.
- **REQ-3** When a check asks for messages in order, the proofstack CLI shall pass only when they arrived in that order, and otherwise name the first one that is missing or early.
- **REQ-4** Where a client uses the Phoenix protocol, the proofstack CLI shall join and leave channels, match replies to what they answer, and keep the connection alive with heartbeats.
- **REQ-5** When a client reconnects, the proofstack CLI shall number its new connection, so a check can tell what arrived before and after.
- **REQ-6** When a live step finishes, the evidence page shall show a timeline of messages with a lane for each client, with secret values masked.
- **REQ-7** If a connection is refused, drops on its own or never answers a join, then the proofstack CLI shall fail the step and say which client and what the server said.
- **REQ-8** If a live step is malformed, then the proofstack CLI shall refuse the plan when it validates it.

## Scenarios

### SC-1 Two people hear a message posted over HTTP, in order

Covers: REQ-1, REQ-2, REQ-3

- Given Ana and Ben are in the tea room over plain WebSockets
- When Ana says two things and a third is posted over HTTP
- Then Ben hears all three, once each and in that order, and Cam in another room hears none

### SC-2 A Phoenix channel: join, reply, leave

Covers: REQ-1, REQ-2, REQ-4

- When Ana and Ben join a Phoenix topic, Ana says something, and Ben leaves
- Then Ana's push is answered with the message's id, Ben hears the message, Ana hears that Ben left, and Ben hears nothing said after that

### SC-3 A client that drops and comes back catches up

Covers: REQ-1, REQ-4, REQ-5

- When Ben's connection drops, a message is posted, and Ben connects and joins again
- Then the answer to Ben's second join holds the missed message, and new messages reach Ben's second connection

### SC-4 A refusal can be the thing a step checks

Covers: REQ-2, REQ-7

- When someone connects with the wrong key, joins a topic they may not, or is removed from the chat
- Then a check on that event passes, and sees what the server said

### SC-5 A live step says what went wrong

Covers: REQ-3, REQ-6, REQ-7

- When checks expect the wrong order, a client is refused without a check for it, and a server closes a client
- Then each step fails and names the client, the message or the server's own words, and the evidence page shows each client's messages in its own lane with the key masked

### SC-6 Malformed live steps don't validate

Covers: REQ-8

- When a plan sends from a client that never connected, joins a topic without Phoenix, and checks that nothing arrived without listening first
- Then proofstack validate refuses it and names each problem

### SC-7 The same plan runs from Hurl files

Covers: REQ-1, REQ-2

- When the chat scenarios are written as Hurl files and run
- Then they read back to the same plan and pass
