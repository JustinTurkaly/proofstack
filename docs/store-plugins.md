# Store plugins

Envstack knows Postgres, Redis, Pulsar, Aerospike, WireMock mocks and HTTP services. Any other store plugs in as an executable on PATH named `envstack-store-NAME`. Nothing in Envstack or Proofstack changes.

- **Envstack** uses the plugin for a stack component whose address starts `NAME://` and that no built-in store takes. `envstack data stores`, `schema`, `insert` and `clear` then work on it, and so do factories, datasets and reset points. The store's name is the component's name, and any path after a dot (`docs.customers`) goes to the plugin.
- **Proofstack** uses it for a data step whose `store` is `NAME`. The step may set `path` and `key`, and the records it reads are checked like any other rows.

`examples/store-plugins/envstack-store-jsonfile` is a working sample in Go that keeps records as JSON lines in a folder.

## The protocol

Each call runs the plugin once, with the action as its only argument. Every action but `describe` gets one JSON request on stdin:

```json
{"protocol": 1, "url": "jsonfile:///data", "path": "customers", "key": "1", "record": {"name": "Acme"}}
```

`url` is the component's address or the data step's connection. `path`, `key` and `record` are sent when there is one. The plugin prints exactly one JSON document on stdout and exits 0.

| Action | Answer |
| --- | --- |
| `describe` | `{"protocol": 1, "kind": "NAME", "actions": ["insert", "read", "clear", "schema"], "sample": {...}}`. `kind` must be the plugin's NAME. `actions` lists what it offers. `sample` is a record it accepts, and is needed when it offers insert. |
| `insert` | `{"record": {...}}`: the record as the store kept it, with any key or default it filled in |
| `read` | `{"records": [...]}`: the records at `path`, or only the one with `key` |
| `clear` | `{}`, once the data at `path` is gone |
| `schema` | `{"schema": {...}}`, in the same shape as `envstack data schema` prints: `store`, `kind`, `key`, `fields` (each with `name`, `type`, `nullable`), `references` |

When the store says no, such as a record it won't take, the plugin exits 1 and prints `{"error": {"message": "a record needs a name", "field": "name"}}`. `field` is optional. Envstack reports it as a refused record, with exit code 2.

Any other failure, or an answer with a field the protocol doesn't have or without one it needs, stops the command. The message names the plugin and the action, and shows the first mismatch:

```
store plugin envstack-store-broken describe: answered with JSON that doesn't match the protocol: json: unknown field "color"
```

A call that runs longer than 30 seconds is stopped.

## Conformance

```
envstack conformance store NAME --url ADDRESS [--path PATH] [--json]
```

This runs the suite every store passes against the plugin and reports each case. It clears what the store holds at PATH, so point it at a scratch store. It exits 0 when every case passes, 1 when one fails, and 3 when no plugin by that name is on PATH.

| Case | Checks |
| --- | --- |
| SP-1 | describe answers with protocol 1, its kind and the actions it offers |
| SP-2 | schema answers with the store's fields |
| SP-3 | clear leaves nothing to read |
| SP-4 | insert returns the sample record as the store kept it |
| SP-5 | read finds the record insert wrote |
| SP-6 | an action the plugin doesn't know fails |
| SP-7 | clear removes what insert wrote |

A case that needs an action the plugin doesn't offer is skipped. When describe fails, the rest are skipped.
