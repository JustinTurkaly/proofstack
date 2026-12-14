# Envstack drafts factories from live schemas and keeps them current

Writing the first factories by hand is slow. envstack data infer drafts them from what the stack already says: each Postgres table's columns, checks and foreign keys, each Pulsar topic's registered schema, and each POST in a service's OpenAPI file. envstack data lint then checks every factory against the live schemas, so a migration that renames a column shows up before a test fails. This plan brings up an ads console with no factories, drafts them, makes a record from each without edits, and shows lint catching a renamed column. CI takes the stack down after the plan.

## Requirements

- **REQ-1** When data infer runs, the envstack CLI shall draft one factory per Postgres table, taking values from column types, enum types and checks, refs from foreign keys, and leaving out columns that have defaults or may be null.
- **REQ-2** Where a service names an OpenAPI file, the envstack CLI shall draft a via: api factory for each POST operation with a JSON body.
- **REQ-3** Where a Pulsar topic has a registered JSON or Avro schema, the envstack CLI shall draft a factory for its messages.
- **REQ-4** If a drafted file already exists, then the envstack CLI shall keep it unless --force is given.
- **REQ-5** When data infer runs, the envstack CLI shall list every value it guessed, beside the field in the file and in its output.
- **REQ-6** The envstack CLI shall draft factories that each make a valid record without edits.
- **REQ-7** When data lint runs, the envstack CLI shall report each factory field, ref or value that the live schema no longer allows, and each required column a factory leaves out, each with a fix.

## Scenarios

### SC-1 Infer drafts factories from tables, a topic schema and an OpenAPI file

Covers: REQ-1, REQ-2, REQ-3, REQ-4, REQ-5

- When I start the console stack, which has no factories yet
- Then Postgres, Pulsar and the console are healthy
- When the console's topic gets its JSON schema registered
- Then the broker has the schema
- When I run envstack data infer
- Then it writes a file per database, per topic dependency and per OpenAPI file, skips the migration table and lists its guesses
- When I read the drafted advertiser, media, user and token factories
- Then values come from the checks and the enum type, refs from the foreign keys, and columns with defaults are left out
- When I read the drafted API factory
- Then it posts the OpenAPI body's required fields, refs the advertiser in the path and captures the new id
- When I run infer again
- Then it drafts nothing new, leaves the files as they were, and writes them again only with --force

### SC-2 Every drafted factory makes a valid record without edits

Covers: REQ-6

- When I make one record from each drafted factory
- Then all eight make a record, the API one through the console
- When I count the rows and read the topic
- Then the tables hold the records and their parents, and the message follows the schema

### SC-3 Lint checks the factories against the live schemas

Covers: REQ-7

- When I lint the drafted factories
- Then every one matches, and the API factory is left to the API
- When a test migration renames advertisers.name to display_name and I lint
- Then it exits 2 with the stale field and the column now left empty, each with a fix
- When the migration is undone and I lint again
- Then there are no problems
