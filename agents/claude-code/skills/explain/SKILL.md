---
name: explain
description: List everything Proofstack and Envstack can do, grouped by area, and explain it in plain words. Use when someone asks what these tools can do, what features or commands they have, whether they can do a particular thing, or which command does it.
allowed-tools: Bash(proofstack:*), Bash(envstack:*)
---

# Explain: what Proofstack and Envstack can do

Both tools list their own capabilities from the same registry their commands and MCP tools come from, so the list is never out of date. Read it from them; don't answer from memory.

1. Get both lists:

   ```sh
   proofstack explain --json
   envstack explain --json
   ```

   Each prints `areas`, and each area has `capabilities`: the `command`, a `usage` line to run, an `about` line, and the `mcp_tool` that serves it, if any. `count` is how many there are.

2. If the person asked about one thing (replay, seed data, approvals, running without Docker), narrow it with a topic. A topic matches the start of a word in an area, command, usage or description:

   ```sh
   proofstack explain replay --json
   envstack explain native --json
   ```

   Exit code 2 means nothing matched. Try a shorter or different word before saying the tools can't do it.

3. Answer in plain words. Lead with the answer to what they asked. For a general "what can it do", give one short line per area for each tool, then offer to go deeper on any area. For a "can it do X", say yes or no, name the command from `usage`, and say what it does from `about`. Proofstack goes from requirements to a test plan to evidence; Envstack brings up the real system those tests run against.

4. For a command's flags, or the loop step by step, point to what the tools print rather than repeating it:

   ```sh
   proofstack guide
   envstack guide
   ```

   `proofstack help` and `envstack help` list every command with its flags.

The plugin's other skills do the work these commands describe: scope, plan, verify, features and review for Proofstack, and stack-onboard, stack-up, stack-debug and stack-data for Envstack. Name the one that fits when the person wants to do something, not only hear about it.
