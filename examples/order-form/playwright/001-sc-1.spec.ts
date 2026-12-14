// SC-1: Place an order
// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:
// proofstack read gives back the plan it holds, and proofstack run runs it.
import { test, expect, step, v } from './proofstack';

test("SC-1: Place an order", {
  annotation: [
    { type: "summary", description: "A shopper picks a size, sends the form and sees their order." },
  ],
}, async ({ page }) => {
  await step("SC-1.1", "Open the order form", async () => {
    await page.goto(v("{{base_url}}/form.html"));
    await expect.soft(page.locator("h1")).toHaveText("Order form");
    await expect.soft(page.locator("li.item")).toHaveCount(2);
    await expect.soft(page.locator(".error").first()).not.toBeAttached();
  });

  await step("SC-1.2", "Type a name", async () => {
    await page.getByRole("textbox", { name: "Name", exact: true }).fill("Ada");
  });

  await step("SC-1.3", "Pick the large size", async () => {
    await page.getByTestId("size").selectOption("Large");
  });

  await step("SC-1.4", "Send the order", async () => {
    // critical
    await page.getByRole("textbox", { name: "Name", exact: true }).press("Enter");
    await expect.soft(page.locator("[data-testid=\"out\"]")).toHaveText("Hello Ada (Large)");
  });
});
