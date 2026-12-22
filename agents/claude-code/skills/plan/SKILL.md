---
name: plan
description: Turn agreed requirements into a reviewable test plan, written as Plan IR, emitted as test files and rendered as a plan page. Use after scoping, when someone asks to plan tests, write acceptance tests, or get a test plan reviewed.
allowed-tools: Bash(proofstack:*), Read, Write, Edit
---

# Plan: a test plan people can review

You write the plan as Plan IR JSON, not as test code. The CLI checks it, writes the tests and draws the page, so the plan stays checkable before anything runs.

1. Read what you need:

   ```sh
   proofstack status tests/e2e/<feature> --json
   proofstack spec read tests/e2e/<feature>/spec.md --json
   proofstack schema plan
   proofstack formats --json
   ```

   Also read the code or API description the tests will call (routes, an OpenAPI file, existing tests), so requests and checks match what really exists.

2. Write `plan.json` (outside the test folder, for example `tests/e2e/<feature>.plan.json`):
   - One scenario per behaviour, ids `SC-1`, `SC-2`, with `covers` naming the requirement ids. Every requirement is covered by at least one scenario.
   - Steps `SC-1.1`, `SC-1.2`, each a single request or action, with `expect` checks a reviewer can read: status, a field's value, a header.
   - Variables for anything that changes between environments (`base_url`), and `"secret": true` with no value for tokens and passwords.
   - `title`, and `ticket` when there is one.
   - When a requirement talks about stored data ("the system shall save…", "when a draft exists…"), make the data and check it, rather than leaning on what happens to be in the database:
     - start with a `seed` step that makes the records the scenario needs from an Envstack factory (`{"factory": "db.app.drafts:active", "as": "draft"}`) or loads a dataset (`{"dataset": "demo"}`). `envstack data list --json` shows the factories and datasets. Later steps use the record's fields as `{{draft_id}}`, `{{draft_name}}`.
     - after the request that changes data, add a `sql` step that checks the rows it wrote, with `params` taken from captures or seeded fields.
   - When a requirement talks about being told something live ("others in the room shall see…", "when a client reconnects…"), add a `live` step: named WebSocket clients that connect, join and send, with `rows` checks on what each heard. `proofstack schema plan` has its shape. Set `listen_ms` when the check is that nothing arrived.
   - When a requirement is about a voice call ("everyone hears the caller", "captions appear"), use `live` clients with `protocol: livekit`, give each one a tone to `play`, and check `heard` and `caption` rows. "Calls" in docs/cli.md has the rest. How a call sounds is for a person to check, so say so in the plan.
   - When a requirement gives a time ("within 200 ms", "starts in under two seconds"), add a `speed` step with that number as its limit, rather than a `duration` check on one request.
   - When a requirement is about a native app's screen (Mac, iPhone), use `app` steps, one scenario for each Xcode UI test, and check what the screen shows with subject `shown`. `proofstack emit --to xcuitest` writes the Swift helper; "App steps" in docs/cli.md has the rest.

3. Check it, write the tests, and check them:

   ```sh
   proofstack validate tests/e2e/<feature>.plan.json --json
   proofstack emit --to hurl -o tests/e2e/<feature> tests/e2e/<feature>.plan.json --json
   proofstack lint tests/e2e/<feature> --json
   proofstack coverage tests/e2e/<feature> --json
   ```

   Fix every error and every uncovered requirement, then emit again. Emitting the same plan twice writes the same files and keeps an approval. Emitting a changed plan overwrites edits made to the test files and clears the approval, so it needs a new review.

4. Draw the plan page and share it:

   ```sh
   proofstack plan -o plan.html tests/e2e/<feature>
   proofstack publish --site site plan.html --json
   ```

   Post the plan link where the work is tracked (the ticket or the PR) if you have a tool for that, and say what it covers in a sentence.

5. Wait for approval. People approve by adding the `plan-approved` label to the ticket and ask for changes in chat. When it's approved, set `"status": "Approved"` in the folder's `proofstack.json`. Don't run the tests against shared environments before then.

From here on, the test files are the source of truth: edit them, and use `proofstack read tests/e2e/<feature> --json` to see the plan they hold.

Next: the verify skill.
