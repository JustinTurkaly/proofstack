# proofstack-playwright

The Playwright back end for Proofstack, as a plugin. It writes Plan IR browser steps (`kind: "ui"`) as Playwright tests, reads the tests back into Plan IR after a person edits them, and runs them in Chromium, turning the results into Run IR with a screenshot of each step that stops a test.

It speaks the plugin protocol in [docs/plugins.md](../../docs/plugins.md), so Proofstack finds it as `proofstack-playwright` on `PATH`.

## Set up

```sh
cd adapters/playwright
npm ci                                       # installs @playwright/test
npm test                                     # builds to dist/ and runs the unit tests
npx playwright install --with-deps chromium  # the browser the tests run in
export PATH="$PWD/bin:$PATH"
proofstack formats                           # lists playwright as a plugin
```

## Use

```sh
proofstack emit --to playwright -o examples/order-form/playwright examples/order-form/ir/plan.json
python3 -m http.server 8097 -d examples/order-form/site &   # the made-up page the example tests
proofstack run --html evidence.html examples/order-form/playwright
proofstack plan -o plan.html examples/order-form/playwright
```

`run` exits 3 with the install command if Chromium is missing.

`proofstack run --record gif` (or `mp4`, or `png` for screenshots) films the tests as they use the product. Proofstack sets `PROOFSTACK_RECORD_DIR`, and `step()` in `proofstack.ts` takes a 1280x800 screenshot after each step, with a caption bar (`SC-1 · Type a name`, or `· failed: expected "Hello Ada (Large)", got "Hello Ada (Small)"`). Proofstack makes one clip per scenario from them with ffmpeg. Before each screenshot, every field and piece of text holding the value of a secret variable is covered, and so is every password field; when the page can't be checked, that step has no screenshot. Content inside an iframe is not checked. Folders written by an older version need `proofstack emit` again to take screenshots; until then, Proofstack films the evidence page instead and says why.

Mark a key step with a `// critical` line at the top of its body, or a whole scenario with `tag: "@critical"` in the test's options. A key step stays on screen long enough to read, and a failed step longest.

The adapter also films the evidence page for API tests: Proofstack hands it the page and a storyboard, it plays the storyboard in Chromium and returns the screenshots. This works for any test folder, Hurl and curl included, as long as this adapter is on PATH.

## What it writes

One `NNN-id.spec.ts` per scenario, a `proofstack.ts` runtime beside them, and `playwright-plan.json` with the plan's title, ticket and variables (secret values left out). Each plan step is one `test.step`, named `ID: name`, so results map back to steps:

```ts
await step("SC-1.2", "Type a name", async () => {
  await page.getByRole("textbox", { name: "Name", exact: true }).fill("Ada");
});
```

- Targets are found the way a person would point at them: by role and name, by visible text, or by test id.
- Checks are soft (`expect.soft`), so one failed check doesn't hide the others in the same step; the step then fails and the test stops there.
- `{{name}}` in a URL or value is filled in at run time from the variables Proofstack passes in.

`proofstack gallery --before OLD NEW` compares two folders of pictures through this adapter: `proofstack-playwright compare` holds each pair together with Playwright's `toMatchSnapshot` and keeps the picture of what differs. It needs no browser.

Caps: kind `ui`; subject `element`; ops `equals` (`toHaveText`), `contains` (`toContainText`), `count` (`toHaveCount`) and `exists` (`toBeAttached`); feature `not`. For `equals` and `contains` the selector should match one element. HTTP steps, captures and retries are reported as gaps.

## Editing the tests

The `.spec.ts` files are yours to edit. `proofstack read` types what it recognizes (the lines it writes) and keeps anything else: an unknown `await expect...` line becomes a native check, and any other code makes its step a native Playwright step, so nothing is lost or silently changed. Code between steps becomes its own native step.

## Settings

`PROOFSTACK_PLAYWRIGHT_EXPECT_TIMEOUT` and `PROOFSTACK_PLAYWRIGHT_ACTION_TIMEOUT` set the check and action timeouts in milliseconds (default 5000 each). Tests run one at a time in headless Chromium, with no retries.
