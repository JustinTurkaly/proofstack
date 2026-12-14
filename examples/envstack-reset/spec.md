# Envstack puts every store back to a reset point

An agent that runs a test changes the data, and the next test should start from the same place. Once `envstack up` first brings a stack up healthy, it saves a reset point: each Postgres database is copied to a template database inside the same server, and each Redis database's keys are dumped to the instance's folder. `envstack reset` makes the databases again from their templates and loads the keys back, closing the connections in the way, then checks the stack again without restarting anything. `data snapshot NAME` and `data restore NAME` do the same for a named point. This plan runs `envstack` through Proofstack's cli steps against a Postgres set up with one welcome note, a Redis counter and a service that adds notes.

## Requirements

- **REQ-1** When envstack up first brings the stack up healthy, the envstack CLI shall save a reset point of every Postgres database and every Redis key.
- **REQ-2** When I run envstack reset, the envstack CLI shall put every store back to the reset point and check the stack again, without restarting any service.
- **REQ-3** Where the stack loads no dataset, the reset point shall be the state right after setup.
- **REQ-4** When I run envstack data snapshot NAME and later envstack data restore NAME, the envstack CLI shall put the stores back as they were at the snapshot.
- **REQ-5** If connections would block a save or a restore, then the envstack CLI shall close them and report how many it closed.
- **REQ-6** When I run envstack down --keep-data and then envstack up, the envstack CLI shall keep the data and the reset point.

## Scenarios

### SC-1 Up saves a reset point, and reset goes back to it

Covers: REQ-1, REQ-2, REQ-3, REQ-5

- When I run envstack up
- Then it exits 0 healthy, having saved the reset point of the notes database and the Redis keys
- When I add a note
- Then the service counts 2 notes and 1 added
- When I run envstack reset
- Then it exits 0 healthy with both stores restored, the connection it closed counted and the service still on the same process
- When I ask the service for its counts
- Then it is back to the welcome note alone, with nothing added

### SC-2 Snapshots by name

Covers: REQ-4

- When I add a note and run envstack data snapshot one_more
- Then it exits 0 having saved point one_more
- When I run envstack reset
- Then the service is back to one note
- When I run envstack data restore one_more
- Then it exits 0 healthy and the service counts 2 notes and 1 added again
- When I restore a point that was never saved
- Then it exits 2 saying the instance has no such point

### SC-3 Keeping the data across down and up

Covers: REQ-6

- When I run envstack down --keep-data
- Then it exits 0 having kept the data
- When I run envstack up again
- Then the service still counts 2 notes
- When I run envstack reset
- Then it goes back to the reset point saved at first setup
- When I run envstack down
- Then it exits 0 and the saved points are gone
