# Call steps: who joined, who heard whom, and the captions

A chat test can't say whether people in a call hear each other. A live client with protocol `livekit` is a participant in a call on a LiveKit server. It joins as a person or an agent, plays test tones as its microphone, and notes who joined and left, whom it heard, and which captions arrived. Each participant plays its own tone, so a check can tell who was heard. This plan runs against a local LiveKit server.

## Requirements

- **REQ-1** When a live client opens with protocol livekit, the proofstack CLI shall join the named room as that participant, with a token the app made or with the server's own key.
- **REQ-2** When a participant plays a test tone, the proofstack CLI shall record which other participants heard it, from whom and at what pitch.
- **REQ-3** When captions are sent in the call, the proofstack CLI shall record their speaker, text and order for each participant.
- **REQ-4** If a participant is refused, or never hears what a check asks for, then the proofstack CLI shall fail the step and show what each participant heard.
- **REQ-5** When a call step finishes, the evidence page shall show each participant's side of the call, and say that how it sounds still needs a person to listen.
- **REQ-6** If a call step is malformed, or the program that joins calls isn't installed, then the proofstack CLI shall say so and say what to do.

## Scenarios

### SC-1 Two people and an agent talk

Covers: REQ-1, REQ-2, REQ-3

- Given Ana and Ben are in a call and an agent joins
- When each plays a tone
- Then each hears the other two, by their own tone
- And when the agent captions Ana, Ben reads it, first the draft and then the final words
- And when Ben leaves, Ana is told

### SC-2 Joining with the app's own token

Covers: REQ-1

- Given the server made a token for Cam
- When Cam joins with it
- Then Cam is in the call, and hears Dot

### SC-3 A call that goes wrong says how

Covers: REQ-4, REQ-5

- When a plan's participant stays silent, another has a wrong key, and nobody sends a caption that a check asks for
- Then those steps fail and say what was heard instead
- And the page shows each side of the call, and what still needs a person

### SC-4 A plan with mistakes, and a machine that can't join calls

Covers: REQ-6

- When a plan cuts a call and plays a tone no one can tell apart, it doesn't validate
- When the program that joins calls isn't on PATH, the step says so
