// SC-2: Clear the order
// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:
// proofstack read gives back the plan it holds, and proofstack run runs it.
import { test, expect, step } from './proofstack';
import { openForm } from './helpers';

test("SC-2: Clear the order", {
  annotation: [
    { type: "summary", description: "Reset empties what the page shows." },
  ],
}, async ({ page }) => {
  await step("SC-2.1", "Open the order form", async () => {
    await openForm(page);
  });

  await step("SC-2.2", "Type a name", async () => {
    await page.getByRole("textbox", { name: "Name", exact: true }).fill("Grace");
  });

  await step("SC-2.3", "Press Reset", async () => {
    await page.getByText("Reset", { exact: true }).click();
    await expect.soft(page.locator("[data-testid=\"out\"]")).toHaveText("Cleared");
    await expect.soft(page.locator("button")).toHaveCount(1);
  });
});
