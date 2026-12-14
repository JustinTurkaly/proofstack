// SC-2: Step through the Go code behind a request
// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:
// proofstack read gives back the plan it holds, and proofstack run runs it.
import { test, expect, step, v } from './proofstack';

test("SC-2: Step through the Go code behind a request", {
  annotation: [
    { type: "covers", description: "REQ-2, REQ-4" },
  ],
}, async ({ page }) => {
  await step("SC-2.1", "Open the evidence page", async () => {
    await page.goto(v("{{base_url}}/evidence.html"));
  });

  await step("SC-2.2", "Open the order step", async () => {
    await page.getByText("Place an order with the TENOFF coupon", { exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpgo").first()).toBeAttached();
  });

  await step("SC-2.3", "Press Replay", async () => {
    // critical
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"1\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .ln.cur .gk").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] table.rpvars th")).toHaveCount(3);
  });

  await step("SC-2.4", "Press Next", async () => {
    await page.getByRole("button", { name: "Next ▶", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"2\"]").first()).toBeAttached();
  });

  await step("SC-2.5", "Press Next again", async () => {
    // critical
    await page.getByRole("button", { name: "Next ▶", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpvars .n.chg")).toContainText("token");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview")).not.toContainText("demo-token");
  });

  await step("SC-2.6", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-2.7", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-2.8", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-2.9", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-2.10", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-2.11", "Press the right arrow key into the validate call", async () => {
    // critical
    await page.keyboard.press("ArrowRight");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"9\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpcrumb b")).toHaveText("main.orderIn.validate");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpvars tr.open").first()).toBeAttached();
  });

  await step("SC-2.12", "Press Step out", async () => {
    // critical
    await page.getByRole("button", { name: "Step out", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"13\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpcrumb b")).toHaveText("main.(*server).createOrder");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .ln.cur")).toContainText("in.validate()");
  });
});
