import { test, expect } from "@playwright/test";

test("methods 47 through 54 expose variants, preserved artifacts and independent results", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  for (const id of [47, 48, 49, 50, 51, 52, 53, 54]) {
    await page.goto(`/methods/${id}`);
    await expect(page.locator(".method-hero")).toContainText(`METHOD ${id}`);
    await expect(page.locator(".research-compatibility")).toContainText("Dependencies available");
    await page.getByLabel("Deterministic repetitions").fill("1");
    await page.getByLabel("Method control / variant", { exact: true }).selectOption("1");
    if (id === 48 || id === 50) {
      await page.getByText("Protocol configuration and optional input", { exact: true }).click();
      await page.getByLabel("Specimen IP version").selectOption("ipv6");
    }
    await page.getByRole("button", { name: "Run offline protocol analysis", exact: true }).click();
    await expect(page.locator(".research-result")).toContainText("Original artifacts and reproducibility hashes");
    await expect(page.locator(".research-result")).toContainText("Endpoint acceptance and application success were not measured");
    await page.getByText("Method-specific measurements", { exact: true }).click();
    await expect(page.locator(".research-result")).toContainText("input.bin");
  }
  expect(errors).toEqual([]);
});
