# campaign-sync in the three models

Hand-written examples of each model for the campaign-sync feature, checked against the schemas in CI:

- `spec.json`: Spec IR, the three requirements and their scenarios.
- `plan.json`: Plan IR, the same steps as the `.hurl` files one folder up.
- `run.json`: Run IR for a **made-up failing run**, where the API names the wrong field in SC-2. It shows what a failure looks like; it is not a real result.

```sh
go run ./cmd/proofstack validate examples/campaign-sync/ir/*.json
```
