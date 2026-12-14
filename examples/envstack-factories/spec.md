# Envstack factories make seed records

Tests that carry hand-written SQL and fixtures break whenever a table changes. A factory knows how to make one kind of record with sensible defaults, so a test asks for a synced campaign and gets one, with its advertiser, its sync rows and its event. This plan brings up a small ads console (Postgres, Pulsar and a console service with an API), makes Ad Tracer-like records from the factories in its envstack/factories folder, reads back the rows and the Pulsar message they produced, makes a campaign through the console's API, checks the errors, and shows that the same seed gives identical rows. CI takes the stack down after the plan.

## Requirements

- **REQ-1** The envstack CLI shall read factories from envstack/factories/*.yaml and check them against the published factory schema, listing every problem.
- **REQ-2** When a factory makes a record, the envstack CLI shall use the factory's defaults for every field not set with --set.
- **REQ-3** When a seed is given, the envstack CLI shall make the same sequences, generated values and fake data from the same state on every load.
- **REQ-4** Where traits are named, the envstack CLI shall apply them in order, later ones overriding earlier ones.
- **REQ-5** When a field is a ref to another factory and no value is set, the envstack CLI shall make the referenced record first and use its key.
- **REQ-6** Where a factory or trait lists also records, the envstack CLI shall write them after the main record, one per item with each.
- **REQ-7** Where a factory sets via api, the envstack CLI shall make the record through the service's API and capture the listed fields.
- **REQ-8** When a record is made with --as NAME, the envstack CLI shall keep it so later values can use it by name.
- **REQ-9** If a made record breaks a constraint in its store, then the envstack CLI shall exit 2 with the store's error, naming the factory, trait and field.

## Scenarios

### SC-1 Factories are read from YAML and checked

Covers: REQ-1

- When I run envstack up on the ads stack
- Then Postgres, Pulsar and the console service are healthy
- When I list the factories
- Then each comes with its store and traits
- When a factories file has mistakes
- Then it exits 2 and lists every problem with its file, path and fix
- When the shape is right but a generator or ref is wrong
- Then each one is named
- When I ask for the factory schema
- Then envstack prints it

### SC-2 Ad Tracer-like records from factories

Covers: REQ-2, REQ-4, REQ-5, REQ-6, REQ-8

- When I make a synced campaign with no values given
- Then it makes its advertiser first through the ref, uses the defaults, and writes one sync row per platform and an event
- When I read the sync rows from Postgres
- Then both platforms are there, synced
- When I read the event from Pulsar
- Then the console's campaign.synced event names the campaign and its platforms
- When I make an advertiser with a trait and a value of my own, kept as acme
- Then the trait and my value win over the defaults
- When I make a campaign for acme with two traits
- Then it uses acme's id instead of making an advertiser, and the later trait wins
- When I count acme's campaigns in Postgres
- Then the one campaign is there

### SC-3 Records made through the console's API

Covers: REQ-7

- When I make a campaign through the console's API for acme
- Then the console writes it and the id comes back captured from its answer
- When the console's own rule refuses the campaign
- Then it exits 2 with the console's words and the factory's name

### SC-4 Constraint errors and seeds

Covers: REQ-3, REQ-9

- When a trait breaks a check constraint
- Then it exits 2 with Postgres's error, naming the factory, the trait and the field
- When I reset the stack and make the same seed twice, resetting between
- Then both loads write identical rows
