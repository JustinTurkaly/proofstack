// SC-7: Read the polished replay
// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:
// proofstack read gives back the plan it holds, and proofstack run runs it.
import { test, expect, step, v } from './proofstack';

test("SC-7: Read the polished replay", {
  annotation: [
    { type: "covers", description: "REQ-1, REQ-2, REQ-3, REQ-4" },
  ],
}, async ({ page }) => {
  await step("SC-7.1", "Open the evidence page", async () => {
    await page.goto(v("{{base_url}}/evidence.html"));
    await expect.soft(page.locator("[id=\"SC-1.1\"] .json .jk").first()).toBeAttached();
    await expect.soft(page.locator("[id=\"SC-1.1\"] .json")).toContainText("\"total_cents\"");
    await expect.soft(page.locator("[id=\"SC-1.1\"] .json .jnum").first()).toBeAttached();
  });

  await step("SC-7.2", "Open the order step", async () => {
    await page.getByText("Place an order with the TENOFF coupon", { exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpgo").first()).toBeAttached();
  });

  await step("SC-7.3", "Press Replay", async () => {
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"1\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .ln.cur .gk").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .ln.cur")).toHaveCount(1);
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] a.rpfile[href^=\"vscode://file/\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] a.rpfile")).toHaveText("examples/replaydemo/main.go:61");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] a.rpgh[href*=\"/blob/\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] table.rpvars th")).toHaveCount(3);
  });

  await step("SC-7.4", "Press Next", async () => {
    await page.getByRole("button", { name: "Next ▶", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"2\"]").first()).toBeAttached();
  });

  await step("SC-7.5", "Press Next again", async () => {
    await page.getByRole("button", { name: "Next ▶", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpvars .n.chg")).toContainText("token");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview")).not.toContainText("demo-token");
  });

  await step("SC-7.6", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-7.7", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-7.8", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-7.9", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-7.10", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-7.11", "Press the right arrow key into the validate call", async () => {
    await page.keyboard.press("ArrowRight");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"9\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpcrumb b")).toHaveText("main.orderIn.validate");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpvars")).toContainText("orderIn");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpvars tr.open").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpvars tr.l1").first()).toBeAttached();
  });

  await step("SC-7.12", "Close the order's fields", async () => {
    await page.getByRole("button", { name: "Show the parts of in", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpvars tr.open")).toHaveCount(0);
  });

  await step("SC-7.13", "Pick Cursor as the editor", async () => {
    await page.getByRole("combobox", { name: "Open code in", exact: true }).selectOption("Cursor");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] a.rpfile[href^=\"cursor://file/\"]").first()).toBeAttached();
  });
});
