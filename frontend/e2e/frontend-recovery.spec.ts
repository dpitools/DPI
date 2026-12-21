import { test, expect } from "@playwright/test";

test("startup reconnects when the initial backend request fails", async ({ page }) => {
  let attempts = 0;
  await page.route("**/api/v1/session", async route => {
    if (++attempts === 1) await route.abort("connectionrefused");
    else await route.continue();
  });
  await page.goto("/dashboard");
  await expect(page.getByRole("heading", { name: "Overview", exact: true })).toBeVisible();
  expect(attempts).toBeGreaterThan(1);
});

test("stop remains available when one activity status source fails", async ({ page }) => {
  await page.route("**/api/v1/experiments/status?*", route => route.fulfill({
    status: 503, json: { error: { message: "Unavailable status" } },
  }));
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  await page.goto("/dashboard");
  await expect(page.getByRole("heading", { name: "Overview", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "STOP experiment", exact: true })).toBeEnabled();
  await page.waitForTimeout(1200);
  await expect(page.getByRole("button", { name: "STOP experiment", exact: true })).toBeEnabled();
});
