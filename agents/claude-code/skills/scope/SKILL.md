---
name: scope
description: Turn a conversation, ticket or feature idea into numbered EARS requirements in spec.md, with open questions kept apart. Use when someone asks to scope a change, write requirements or acceptance criteria, or start the proofstack loop.
allowed-tools: Bash(proofstack:*), Read, Write, Edit
---

# Scope: requirements first

You turn what people said into requirements the plan and the tests can point at. Every later step finds things by these ids, so get them right here.

1. If this is your first proofstack call in this session, read the loop once:

   ```sh
   proofstack guide
   ```

2. Pick the test folder for this change (for example `tests/e2e/<feature>`). Check where it stands:

   ```sh
   proofstack status tests/e2e/<feature> --json
   ```

   If it already has a spec, read it and change it rather than starting over. Keep the ids that exist.

3. Write `spec.md` in that folder, in this shape:

   ```markdown
   # <Feature title>

   <One or two sentences: who wants this and why.>

   ## Requirements

   - **REQ-1** When <trigger>, the <system> shall <response>.
   - **REQ-2** If <unwanted condition>, then the <system> shall <response>.
   - **REQ-3** While <state>, the <system> shall <response>.
   ```

   - One behaviour per requirement, in EARS form, and each one testable: name the status code, the field, the state.
   - Number from REQ-1 and never reuse an id; mark a dropped one as dropped instead of renumbering.
   - Write only what people asked for or agreed to. What's unclear goes under `## Open questions`, as questions, not requirements.

4. Check it, and fix every issue it reports:

   ```sh
   proofstack spec read --strict tests/e2e/<feature>/spec.md --json
   ```

5. Hand it over. Show the requirements and the open questions. If the work has a ticket and you have a tool for it (such as Linear), put the requirements in the ticket's description, word for word, and the open questions in a comment. Ask the person to answer the questions before you plan.

Next: the plan skill, once the requirements are agreed.
