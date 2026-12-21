import { test, expect } from "@playwright/test";

test("all 57 methods are listed and TCP research profiles execute independently", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", error => errors.push(error.message));
  await page.goto("/methods");
  await expect(page.locator(".method-table tbody tr")).toHaveCount(57);
  await expect(page.locator(".method-table thead")).toContainText("CONTROLLED RUN MODES");
  await expect(page.locator(".method-table tbody tr").first()).toContainText("BROWSER");
  await expect(page.locator(".notice").first()).toContainText("55–57");
  await expect(page.locator(".notice").first()).not.toContainText("reserved");

  for (const id of [55, 56, 57]) {
    await page.goto(`/methods/${id}`);
    await expect(page.locator(".method-hero")).toContainText(`METHOD ${id}`);
    await expect(page.locator(".research-compatibility")).toContainText("Dependencies available");
    const modes = page.getByLabel("Experiment execution mode");
    for (const supportedMode of ["offline", "local-endpoint", "live"]) {
      await expect(modes.locator(`option[value="${supportedMode}"]`)).toHaveCount(1);
    }
    await modes.selectOption("offline");
    await expect(modes).toHaveValue("offline");
    await page.getByText("Parser profiles (default: method's registered profiles)", { exact: true }).click();
    const profiles = page.locator(".research-method input[type=checkbox]");
    await expect(profiles).toHaveCount(2);
    await profiles.first().check();
    await page.getByLabel("Deterministic repetitions").fill("1");
    await page.getByRole("button", { name: "Run offline protocol analysis", exact: true }).click();
    await expect(page.locator(".research-result")).toContainText("Original artifacts and reproducibility hashes");
    await expect(page.locator(".research-result")).toContainText("Endpoint acceptance and application success were not measured");
    await expect(page.locator(".research-comparison").first().locator(".research-parser-grid > .card")).toHaveCount(1);
  }
  await page.goto("/methods/41");
  await expect(page.getByText("Parser profiles (default: method's registered profiles)", { exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});
