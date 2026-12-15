---
name: stack-data
description: Draft Envstack factories from the live schemas, trim them, and build the datasets a set of requirements needs, then lint them. Use when someone asks for seed data, test data, fixtures, factories or a dataset, or when a plan needs records that don't exist yet.
allowed-tools: Bash(envstack:*), Read, Edit, Write, Grep, Glob
---

# Stack data: factories from the schema, datasets from the requirements

Factories live in `envstack/factories/*.yaml` and make one kind of record with defaults; datasets live in `envstack/datasets/*.yaml` and are named scenes built from factories. `envstack schema factory` prints the factory file's shape.

1. The stack has to be healthy first (see the stack-up skill), because drafts come from the live schemas. See what exists:

   ```sh
   envstack data stores --json
   envstack data factories --json
   envstack data datasets --json
   ```

2. Draft factories for the stores that don't have one:

   ```sh
   envstack data infer --json
   envstack data schema <store> --json
   ```

   `infer` writes a factory per table, per topic with a registered schema and per POST in a service's OpenAPI file, and lists every guess it made. It never writes over an existing factory file unless you pass `--force`, so after a migration lint the old ones instead of expecting fresh drafts. Check each guess against the schema and the code that writes those records: keep the tables the services under test use, drop the rest, and give fields real defaults, `ref:` for foreign keys, `one_of:` for enums and traits for the states the requirements name (for example `paused` or `shipped`).

3. Build the datasets the requirements need. Read the spec file with the Read tool and, for each scenario's Given, make the records it needs in a dataset, with `outputs` for the ids a plan will use as `{{name}}`. Prefer one small dataset per kind of scene over one big one. Make a single record to try a factory:

   ```sh
   envstack data make <factory> --json
   envstack data make <factory>:<trait> --set <field>=<value> --json
   envstack data load <dataset> --json
   ```

   Loading the same dataset twice with the same seed gives the same rows, and the load becomes the reset point, so `envstack reset --json` gets back to it fast.

4. Lint the factories before you finish, fix every finding, and load every dataset you built once more:

   ```sh
   envstack data lint --json
   envstack data load <dataset> --json
   ```

   Lint checks factories only: fields, refs, allowed values and required columns that no longer match the live schema. It lists what it couldn't check under `skipped` (stores other than Postgres, factories made through an API), so check those by hand or by loading a dataset that uses them. A dataset is right when it loads cleanly. Run lint again after any migration.

Never put real customer data or secret values in a factory or dataset; use the fake generators and variables. Report which factories and datasets you added or changed, and which requirement each dataset is for.
