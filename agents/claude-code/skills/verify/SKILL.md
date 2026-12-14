---
name: verify
description: Run an approved test plan, fix the code until it passes, and share the evidence page. Use when someone asks to verify a change, run the acceptance tests, or attach evidence to a ticket or PR.
allowed-tools: Bash(proofstack:*), Read, Write, Edit
---

# Verify: run, fix, show the evidence

1. Check the plan is approved and see what to run:

   ```sh
   proofstack status tests/e2e/<feature> --json
   ```

   If the stage is `plan_not_approved`, stop and ask for approval (see the plan skill).

2. Run it:

   ```sh
   proofstack run --html evidence.html tests/e2e/<feature> --json
   ```

   Secrets come from `PROOFSTACK_VAR_<name>` in the environment; never write them into files. Exit 1 means some tests failed; the answer lists only the failing steps, with what was expected and what came back. For one step in full:

   ```sh
   proofstack show SC-2.1 tests/e2e/<feature> --json
   ```

   If a step fails in a Go service you can run under Delve, run again with `--replay NAME=127.0.0.1:PORT` and read `proofstack replay show DIR STEP --json`: it lists each line the request ran, with the values, so you can see where it went wrong instead of guessing.

3. Fix and run again. Change the code under test, not the test, unless the test is wrong about the requirement; if it is, say so and fix the test in the same change. If a step fails because the seed data lacks what the journey needs, leave it failing and write the reason in that feature's Gotchas (see the features skill); don't weaken the step to pass. Stop after 5 runs that still fail and report what's left, with the failing step ids.

4. When it passes, share the evidence:

   ```sh
   proofstack coverage tests/e2e/<feature> --json
   proofstack coverage --features features --json   # if the repo has a feature map
   proofstack publish --site site plan.html evidence.html --json
   ```

   Post the evidence link on the PR and the ticket if you have tools for them, with the one-line result (for example "All 7 steps passed, every requirement covered"). If any requirement isn't covered, say which.

   If you open the PR, end its description with an `## Agent usage` section of what you actually saw: the model you ran as, how many separate review passes it had, and the time from your first commit to marking it ready. Leave out tokens and cost unless a tool showed you real numbers, and never estimate them. CI adds the PR's Actions minutes to its Proofstack comment beside this section.
