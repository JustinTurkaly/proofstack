# Speed steps: limits that fail a plan

One quick answer doesn't show that something is fast. A speed step measures one thing many times, in rounds, and holds the numbers to limits. Machines that run tests are often busy with something else, so each limit is judged on the middle round: one bad round can't fail a plan, and one lucky round can't pass it. This plan runs against a small server whose pages have known speeds, and a chat server for messages.

## Requirements

- **REQ-1** When a speed step runs, the proofstack CLI shall run the warm-up, then the number of samples and rounds the step asks for, and record the percentiles, maximum, mean, errors and rate.
- **REQ-2** If a measured number breaks a limit, then the proofstack CLI shall fail the step and give the number beside the limit.
- **REQ-3** The proofstack CLI shall judge each limit on the middle round, and record every round's number.
- **REQ-4** If rounds disagree about a limit, then the evidence page shall say so and show each round.
- **REQ-5** When a speed step measures start-up, the proofstack CLI shall time from launch to the ready sign, and stop the program after each sample.
- **REQ-6** When a speed step measures a live message, the proofstack CLI shall time from the send to its arrival at each listening client.
- **REQ-7** If a speed step asks for a percentile that its samples can't support, then the proofstack CLI shall refuse the plan when it validates it.
- **REQ-8** When a speed step finishes, the evidence page shall show the numbers against the limits.

## Scenarios

### SC-1 A page, a command and a start-up stay under their limits

Covers: REQ-1, REQ-3, REQ-5

- When a quick page, a command and a program's start-up are each measured
- Then each stays under its limit, and the start-up that takes 100 ms measures at least that

### SC-2 A message reaches the others fast

Covers: REQ-6

- Given three people are in a room
- When one sends messages and the time until both others have each is measured
- Then 95 in 100 arrive within the limit

### SC-3 One busy round doesn't fail a plan

Covers: REQ-3, REQ-4

- When a page is slow for one round of three
- Then the step passes on its middle round, and says the rounds disagreed

### SC-4 A broken limit fails with the number beside it

Covers: REQ-2, REQ-5, REQ-8

- When a page that takes 30 ms has a 10 ms limit, a page fails one request in four, and a program never gets ready
- Then each step fails, and says the number and the limit, how many failed, or what the program printed

### SC-5 A plan can't ask for more than its samples show

Covers: REQ-7

- When a plan checks a 99th percentile with 20 samples, uses an even number of rounds, and sets no limit at all
- Then proofstack validate refuses it and names each problem
