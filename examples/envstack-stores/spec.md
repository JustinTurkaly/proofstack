# Envstack writes to every store through one interface

Factories and datasets need to put data wherever a stack keeps it, and an agent needs to see what each place expects. `envstack data stores` lists every store the running stack offers: each Postgres table (named dependency.database.table), each Redis, each WireMock mock and each host service's API. `data schema STORE` describes one store in the same JSON shape for every kind, `data insert STORE RECORD` writes a record and prints it as the store kept it, and `data clear STORE` empties it. This plan runs them through Proofstack's cli steps against a Postgres with advertisers and campaigns, a Redis, a mocked ad platform and a small service.

## Requirements

- **REQ-1** When I run envstack data stores, the envstack CLI shall list every store the running stack offers, each with its name and kind.
- **REQ-2** When I run envstack data schema STORE, the envstack CLI shall describe its fields, key, defaults, enum values, checks and references in one JSON shape for every kind.
- **REQ-3** When I run envstack data insert STORE RECORD, the envstack CLI shall write the record and print it as the store kept it, with generated keys and defaults filled in.
- **REQ-4** If the store refuses a record, then the envstack CLI shall exit 2 with the store's own words and a fix.
- **REQ-5** When I run envstack data clear STORE on a Postgres table, the envstack CLI shall empty it, the tables that point at it, and its id sequences.
- **REQ-6** Where the store is a Redis, the envstack CLI shall take a key, a value and a time to live as a record, and clear only the keys that match the store's pattern.
- **REQ-7** Where the store is a WireMock mock, the envstack CLI shall take a stub as a record, and clear by putting the stubs back to the mock's folder.
- **REQ-8** Where the store is a host service, the envstack CLI shall send each record as a request to its API, counting a status of 400 or more as refused.
- **REQ-9** If a store can't be reached, then the envstack CLI shall exit 1 naming the store and pointing to envstack health.

## Scenarios

### SC-1 Listing the stores and reading a schema

Covers: REQ-1, REQ-2

- When I run envstack up
- Then it exits 0 healthy
- When I run envstack data stores
- Then it lists the service, the Redis, both Postgres tables and the mock, each with its kind
- When I read the campaigns table's schema
- Then it shows the key, the generated id, the enum's values and the reference to advertisers
- When I read the advertisers table's schema
- Then it shows the generated key's default and the currency check

### SC-2 Writing to Postgres and clearing it

Covers: REQ-3, REQ-4, REQ-5

- When I insert an advertiser with only a name
- Then it prints the row as Postgres kept it, with the generated id and the default currency
- When I insert a campaign for that advertiser, with a list and a number
- Then it gets id 1, status draft, and the tags and budget as given
- When I insert a campaign for an advertiser that doesn't exist
- Then it exits 2 with Postgres's own words and a fix pointing at the schema
- When I insert a campaign with a status the enum doesn't have
- Then it exits 2 naming the enum
- When I insert a list of two advertisers
- Then it prints both rows
- When I clear the advertisers and insert a campaign again
- Then the campaigns went with them and the ids start again at 1

### SC-3 Redis keys, mock stubs and a service's API

Covers: REQ-6, REQ-7, REQ-8

- When I insert a hash with a time to live and a set
- Then reading the Redis schema lists both keys with their types
- When I clear the keys matching session:*
- Then only the flags key is left
- When I add a stub to the mocked platform
- Then the mock answers it
- When I read the mock's schema
- Then it lists the stub from its folder and the one I added
- When I clear the mock
- Then the added stub is gone and the one from its folder is back
- When I send a new advertiser through the service's API
- Then it prints the service's status and answer
- When the service refuses a record
- Then it exits 2 with the service's answer
- When I try to clear the service
- Then it exits 2, since a service's API has nothing to clear

### SC-4 Stores that can't be reached or don't exist

Covers: REQ-9

- When the Redis is stopped and I read its schema
- Then it exits 1 naming the store and pointing to envstack health
- When I read a table that doesn't exist
- Then it exits 2 and points to the list of stores
- When I run envstack down
- Then it exits 0
