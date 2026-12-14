# Envstack datasets load named scenes

Factories make one record at a time; a test usually wants a whole scene. A dataset names the records to make, can include other datasets, and gives outputs a test can use. This plan brings up a small shop (Postgres, Pulsar and Aerospike), checks that up loads the stack's default dataset into all three, loads it again with a seed and gets the same rows, and shows that reset puts every store back, Pulsar and Aerospike included. CI takes the stack down after the plan.

## Requirements

- **REQ-1** The envstack CLI shall read datasets from envstack/datasets/*.yaml, each listing named records to make from factories with traits, values and count, and check them against the published dataset schema.
- **REQ-2** Where a dataset lists include, the envstack CLI shall load the included datasets first and let the dataset use their records by name.
- **REQ-3** When data load NAME runs, the envstack CLI shall load the dataset from the data up started with, save it as the reset point, and print every record's key as JSON.
- **REQ-4** When a dataset defines outputs, the envstack CLI shall add them to the instance's vars file.
- **REQ-5** When data make runs after a load, the envstack CLI shall make the record without changing the reset point.
- **REQ-6** Where the stack file sets data.default, the envstack CLI shall load that dataset on every up that starts from empty data.
- **REQ-7** If two included datasets make records with the same name, then the envstack CLI shall stop and name both.

## Scenarios

### SC-1 Datasets are read from YAML and checked

Covers: REQ-1, REQ-7

- When I run envstack up on the shop stack
- Then Postgres, Pulsar and Aerospike are healthy and up loaded the stack's default dataset, demo
- When I list the datasets
- Then each comes with what it includes, the records it makes and its outputs
- When a datasets file names a trait and a dataset that don't exist
- Then it exits 2 and lists every problem with its file, path and fix
- When a dataset makes a record that an included dataset already makes
- Then it exits 2 and names both datasets
- When I ask for the dataset schema
- Then envstack prints it

### SC-2 Up loads the default dataset into every store

Covers: REQ-2, REQ-4, REQ-6

- When I count the records up loaded
- Then the included customers, Ava's three orders, the VIP's shipped order and Ava's cart are there
- When I read the dataset's outputs from the instance's vars
- Then customer_id is Ava, the customer the included dataset made
- When I read the first order event from Pulsar
- Then it is one of Ava's orders

### SC-3 Load prints every key, and a seed gives the same rows

Covers: REQ-2, REQ-3

- When I load demo with a seed
- Then it prints the key of every record, counted ones numbered, and the outputs
- When I load demo with the same seed twice
- Then both loads write identical rows, ids included

### SC-4 Reset puts Postgres, Pulsar and Aerospike back to the dataset

Covers: REQ-3, REQ-5

- When a reader subscribes to the order events and I make a customer, a cart and an order on top of the dataset
- Then every store has more records
- When I reset the stack
- Then each store says it was restored, Pulsar and Aerospike from the dataset's records
- When I count the records and the reader's backlog
- Then the stores hold the dataset again and the reader sees only its four order events
