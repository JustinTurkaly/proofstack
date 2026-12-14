// SC-1: Open a step and read what came back
// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:
// proofstack read gives back the plan it holds, and proofstack run runs it.
import { test, expect, step, v } from './proofstack';

test("SC-1: Open a step and read what came back", {
  annotation: [
    { type: "covers", description: "REQ-1, REQ-4" },
  ],
}, async ({ page }) => {
  await step("SC-1.1", "Open the evidence page", async () => {
    await page.goto(v("{{base_url}}/evidence.html"));
    await expect.soft(page.locator(".verdict")).toHaveText("All 5 steps passed");
  });

  await step("SC-1.2", "Open the order step", async () => {
    // critical
    await page.getByText("Place an order with the TENOFF coupon", { exact: true }).click();
    await expect.soft(page.locator("[id=\"SC-1.1\"] .ck.passed")).toHaveCount(2);
    await expect.soft(page.locator("[id=\"SC-1.1\"] .json .jk").first()).toBeAttached();
    await expect.soft(page.locator("[id=\"SC-1.1\"] .json")).toContainText("\"total_cents\"");
  });

  await step("SC-1.3", "Open the step that reads the order back", async () => {
    await page.getByText("Read the order back", { exact: true }).click();
    await expect.soft(page.locator("[id=\"SC-1.2\"] .json")).toContainText("\"tea\"");
  });

  await step("SC-1.4", "Open the step that orders something the shop doesn't sell", async () => {
    // critical
    await page.getByText("Order an item the shop doesn't sell", { exact: true }).click();
    await expect.soft(page.locator("[id=\"SC-1.3\"] .ck.passed").first()).toBeAttached();
    await expect.soft(page.locator("[id=\"SC-1.3\"]")).toContainText("422");
  });
});
