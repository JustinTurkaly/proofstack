# Check the database with sql steps

Plan IR has a `sql` step kind. Proofstack runs it between a back end's own steps, so a plan can call an API or a command and then query Postgres to prove what was written. This plan tests that feature on a throwaway Postgres.

## Requirements

- **REQ-1** When a plan has a sql step, the Hurl and curl back ends shall write it into the test files so that reading them back gives the same step.
- **REQ-2** When a sql step runs, the runtime shall connect with a connection string from a var or the environment.
- **REQ-3** When a sql step runs, the runtime shall run it read-only unless the step sets write.
- **REQ-4** When a sql step has checks, the runtime shall check row_count, row and column with the usual operators, and record the actual value of a failed check.
- **REQ-5** When a sql step captures a value, the runtime shall pass it to later steps, including steps the back end runs.
- **REQ-6** When a sql step runs, the evidence page shall show the query, its rows and a Run query button.
- **REQ-7** The conformance suite shall confirm the curl back end's sql claims against a real Postgres.
- **REQ-8** The runtime shall never write a connection string or its password to Run IR, the evidence page or its output.
- **REQ-9** When a read-only sql step tries to write, the runtime shall fail the step with a message that says how to allow the write.

## Scenarios

### SC-1 Write a row, then prove it from the database

Covers: REQ-2, REQ-3, REQ-4, REQ-5

- When I make the notes table and save a note in steps that may write
- Then the insert returns one row and its id is captured
- When I read the note back by its captured id
- Then one row comes back with the note's text
- When I hand the captured id to a command
- Then the command prints it

### SC-2 A run shows what the database held, and what it did not

Covers: REQ-2, REQ-4, REQ-6, REQ-8, REQ-9

- When I run the fixture, where one check passes, one looks for a missing row and one tries to write without saying so
- Then the run exits 1 with those steps passed, failed and errored
- And the failed check got 0 rows, and the write's error says to set write
- And the evidence page shows the query and a Run query button, and nothing shows the connection string or password

### SC-3 Hurl and curl keep sql steps when they write and read a plan

Covers: REQ-1

- When I emit the fixture to Hurl and to curl and read each back
- Then both plans come back the same, and the Hurl files hold three sql blocks

### SC-4 The conformance suite confirms the sql claims

Covers: REQ-7

- When I run the conformance suite for curl with a database
- Then it confirms kind sql and the row_count, row and column claims, with nothing left untested except kind seed, which needs a stack
