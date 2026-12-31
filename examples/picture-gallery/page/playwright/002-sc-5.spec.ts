// SC-5: Look at one change up close
// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:
// proofstack read gives back the plan it holds, and proofstack run runs it.
import { test, expect, step, v } from './proofstack';

test("SC-5: Look at one change up close", {
  annotation: [
    { type: "covers", description: "REQ-3" },
  ],
}, async ({ page }) => {
  await step("SC-5.1", "Open the gallery", async () => {
    await page.goto(v("{{base_url}}/index.html"));
  });

  await step("SC-5.2", "Open the changed picture", async () => {
    // critical
    await page.getByRole("link", { name: "Difference Cart, Three things in it, what differs in red", exact: true }).click();
    await expect.soft(page.locator("#view-name")).toHaveText("Cart, Three things in it");
    await expect.soft(page.locator("#kinds button")).toHaveCount(3);
    await expect.soft(page.locator("#kinds [aria-pressed=true]")).toHaveText("Difference");
  });

  await step("SC-5.3", "Switch to how it was", async () => {
    await page.getByRole("button", { name: "Before", exact: true }).click();
    await expect.soft(page.locator("#kinds [aria-pressed=true]")).toHaveText("Before");
    await expect.soft(page.locator("#picture[src$=\"before/cart/full.png\"]")).toHaveCount(1);
  });

  await step("SC-5.4", "Go to the next picture", async () => {
    await page.getByRole("button", { name: "Next", exact: true }).click();
    await expect.soft(page.locator("#view-name")).toHaveText("Orders, No orders yet");
  });
});
