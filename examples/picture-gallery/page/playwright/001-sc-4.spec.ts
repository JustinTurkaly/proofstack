// SC-4: Find a picture on the page
// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:
// proofstack read gives back the plan it holds, and proofstack run runs it.
import { test, expect, step, v } from './proofstack';

test("SC-4: Find a picture on the page", {
  annotation: [
    { type: "covers", description: "REQ-1, REQ-6" },
  ],
}, async ({ page }) => {
  await step("SC-4.1", "Open the gallery", async () => {
    await page.goto(v("{{base_url}}/index.html"));
    await expect.soft(page.locator("figure:not([hidden])")).toHaveCount(7);
    await expect.soft(page.locator("h1")).toContainText("3 changed");
  });

  await step("SC-4.2", "Ask for only the changed pictures", async () => {
    // critical
    await page.getByRole("button", { name: "Changed (3)", exact: true }).click();
    await expect.soft(page.locator("figure:not([hidden])")).toHaveCount(3);
    await expect.soft(page.locator("section:not([hidden])")).toHaveCount(3);
  });

  await step("SC-4.3", "Ask for phone pictures", async () => {
    await page.getByRole("combobox", { name: "Size", exact: true }).selectOption("Phone");
    await expect.soft(page.locator("figure:not([hidden])")).toHaveCount(0);
    await expect.soft(page.locator("#none:not([hidden])")).toHaveCount(1);
  });

  await step("SC-4.4", "Ask for all of them again", async () => {
    await page.getByRole("button", { name: "All", exact: true }).click();
    await expect.soft(page.locator("figure:not([hidden])")).toHaveCount(1);
  });

  await step("SC-4.5", "Ask for every size again", async () => {
    await page.getByRole("combobox", { name: "Size", exact: true }).selectOption("Size: all");
    await expect.soft(page.locator("figure:not([hidden])")).toHaveCount(7);
  });

  await step("SC-4.6", "Search for one picture", async () => {
    await page.getByRole("searchbox", { name: "Search", exact: true }).fill("orders YET");
    await expect.soft(page.locator("figure:not([hidden])")).toHaveCount(1);
    await expect.soft(page.locator("figure:not([hidden]) figcaption")).toContainText("No orders yet");
  });
});
