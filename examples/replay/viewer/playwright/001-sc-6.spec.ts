// SC-6: Step through a request on the evidence page
// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:
// proofstack read gives back the plan it holds, and proofstack run runs it.
import { test, expect, step, v } from './proofstack';

test("SC-6: Step through a request on the evidence page", {
  annotation: [
    { type: "covers", description: "REQ-5" },
  ],
}, async ({ page }) => {
  await step("SC-6.1", "Open the evidence page", async () => {
    await page.goto(v("{{base_url}}/evidence.html"));
    await expect.soft(page.locator(".rp[data-step=\"SC-1.1\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview").first()).toBeAttached();
  });

  await step("SC-6.2", "Open the order step", async () => {
    await page.getByText("Place an order with the TENOFF coupon", { exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpgo").first()).toBeAttached();
  });

  await step("SC-6.3", "Press Replay", async () => {
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"1\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .ln.cur")).toHaveCount(1);
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpfile")).toHaveText("examples/replaydemo/main.go:61");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpcrumb b")).toHaveText("main.(*server).authed.func1");
  });

  await step("SC-6.4", "Press Next", async () => {
    await page.getByRole("button", { name: "Next ▶", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"2\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpfile")).toHaveText("examples/replaydemo/main.go:62");
  });

  await step("SC-6.5", "Press Next again", async () => {
    await page.getByRole("button", { name: "Next ▶", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpvars .n.chg")).toContainText("token");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpvars .v.chg")).toHaveText("••••");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview")).not.toContainText("demo-token");
  });

  await step("SC-6.6", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-6.7", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-6.8", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-6.9", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-6.10", "Press the right arrow key", async () => {
    await page.keyboard.press("ArrowRight");
  });

  await step("SC-6.11", "Press the right arrow key into the validate call", async () => {
    await page.keyboard.press("ArrowRight");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"9\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpcrumb b")).toHaveText("main.orderIn.validate");
  });

  await step("SC-6.12", "Press Step out", async () => {
    await page.getByRole("button", { name: "Step out", exact: true }).click();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpview[data-pos=\"13\"]").first()).toBeAttached();
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpfile")).toHaveText("examples/replaydemo/main.go:77");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .rpcrumb b")).toHaveText("main.(*server).createOrder");
    await expect.soft(page.locator("[data-step=\"SC-1.1\"] .ln.cur")).toContainText("in.validate()");
  });
});
