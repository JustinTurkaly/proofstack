# Store plugins

Envstack ships Postgres, Redis, Pulsar, Aerospike, WireMock and HTTP stores. Any other store plugs in as an executable on PATH named envstack-store-NAME that speaks JSON on stdin and stdout. A stack component whose address starts NAME:// is then a store Envstack can insert into, clear and describe, and a Proofstack data step with store NAME reads it. This plan builds the sample plugin, which keeps records as JSON lines in a folder, runs the conformance suite against it and against a plugin that answers wrongly, and reads through it in a data step.

## Requirements

- **REQ-1** When a stack component's address or a data step names a store that isn't built in, the envstack and proofstack CLIs shall use the executable envstack-store-NAME on PATH.
- **REQ-2** The sample store plugin shall answer describe, insert, read, clear and schema with JSON on stdin and stdout.
- **REQ-3** When envstack conformance store NAME runs, the envstack CLI shall run the suite every store passes and report each case.
- **REQ-4** If a store plugin answers with JSON that doesn't match the protocol, then the envstack CLI shall stop, name the plugin and show the first mismatch.

## Scenarios

### SC-1 The sample plugin passes conformance

Covers: REQ-2, REQ-3

- When the sample plugin is built and envstack conformance store jsonfile runs against a fresh folder
- Then every case passes, from describe through insert, read and clear

### SC-2 A plugin that answers wrongly is named with its first mismatch

Covers: REQ-4

- When conformance runs against a plugin whose describe answer has a field the protocol doesn't have
- Then the first case fails naming the plugin and the field, the rest are skipped, and the command exits 1

### SC-3 A data step reads through the plugin

Covers: REQ-1, REQ-2

- When the plugin holds customer Acme on the pro plan and a data step reads store jsonfile
- Then the step matches Acme, counts one customer, and finds the same record by its key
