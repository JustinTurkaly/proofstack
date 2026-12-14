// SC-3: Prove what the database holds
// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:
// proofstack read gives back the plan it holds, and proofstack run runs it.
import { test, expect, step, v } from './proofstack';

test("SC-3: Prove what the database holds", {
  annotation: [
    { type: "covers", description: "REQ-3, REQ-4, REQ-5" },
  ],
}, async ({ page }) => {
  await step("SC-3.1", "Open the database checks' evidence page", async () => {
    await page.goto(v("{{base_url}}/sql.html"));
    await expect.soft(page.locator(".verdict")).toHaveText("All 7 steps passed");
  });

  await step("SC-3.2", "Open the step that reads the note back", async () => {
    // critical
    await page.getByText("Read the note back by its id", { exact: true }).click();
    await expect.soft(page.locator("[id=\"SC-1.3\"] .sqlq")).toContainText("select id, body from proofstack_notes");
    await expect.soft(page.locator("[id=\"SC-1.3\"] .ck.passed")).toHaveCount(3);
  });

  await step("SC-3.3", "Press Run query", async () => {
    await page.locator('[id="SC-1.3"] [data-proofstack="run-query"]').click();
    await expect.soft(page.locator('[id="SC-1.3"] .qrun')).toBeChecked();
  });

  await step("SC-3.4", "Wait for the rows", async () => {
    // critical
    await page.waitForTimeout(1600);
    await expect.soft(page.locator('[id="SC-1.3"] .qrows tbody tr')).toHaveCount(1);
    await expect.soft(page.locator('[id="SC-1.3"] .qrows')).toContainText('hello from proofstack');
  });
});
