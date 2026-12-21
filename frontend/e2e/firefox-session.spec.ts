import { test, expect } from "@playwright/test";
import type { BrowserCapabilities } from "../src/features/research/browserCapabilities";

// Keep the method catalogue and capabilities real. Stop all start requests
// inside the test runner so this matrix cannot create a socket or modify a VPN.
test("Firefox submits the displayed selection for every browser variant of methods 1–20", async ({ page, request }) => {
  test.skip(process.platform !== "linux", "Linux browser adapters");
  await request.get("/api/v1/session");
  const capabilities: BrowserCapabilities = await (await request.get("/api/v1/live/browser/capabilities")).json();
  expect(capabilities.IPVersion).toBe(4);
  const methods = capabilities.Methods.filter(m => m.ID >= 1 && m.ID <= 20);
  expect(methods).toHaveLength(20);
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  await page.route("**/api/v1/live/browser/proxy/start?*", route => route.fulfill({ json: { State: "STOPPED" } }));
  await page.goto("/browser-live");
  await expect(page.getByLabel("Browser", { exact: true })).toHaveValue("firefox");
  await expect(page.getByLabel("Registered method", { exact: true })).toHaveCount(0);
  const method = page.getByLabel("Manual method 1", { exact: true });
  const variant = page.getByLabel("Manual variant 1", { exact: true });
  const path = page.getByLabel("Manual proxy outbound path");
  const start = page.getByRole("button", { name: "Start Firefox proxy", exact: true });
  await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
  const url = "https://example.test:8443/page";
  for (const m of methods) {
    await test.step(`Method ${m.ID}`, async () => {
      expect(m.ManualCompatible).toBe(true);
      expect(m.BrowserVariants.length).toBeGreaterThan(0);
      expect(m.BrowserPaths).toEqual(expect.arrayContaining(["DIRECT", "VPN_TUN"]));
      await method.selectOption(String(m.ID));
      await expect(variant).toHaveValue(String(m.BrowserVariants[0]));
      const passive = m.ID === 12 || m.ID === 13;
      if (passive) {
        await expect(method.locator("option:checked")).toContainText("observation only");
        await expect(variant.locator("option:checked")).toContainText("Observe unchanged HTTPS");
      }
      const target = page.locator('#firefox-local-proxy input[type="url"]');
      if (m.ManualTargetRequired) {
        await target.fill("https://[2001:db8::1]/");
        await expect(start).toBeDisabled();
        await target.fill(url);
      } else await expect(target).toHaveCount(0);
      for (const mode of ["DIRECT", "VPN_TUN", "VPN_PROXY"]) {
        await path.selectOption(mode);
        if (mode === "VPN_TUN") await page.getByLabel("VPN tunnel interface").fill("test-tun");
        if (mode === "VPN_PROXY") await page.getByLabel("Manual VPN upstream").fill("http://127.0.0.1:19876");
        if (!m.BrowserPaths?.includes(mode)) {
          await expect(start).toBeDisabled();
          continue;
        }
        for (const v of m.BrowserVariants) {
          await variant.selectOption(String(v));
          await expect(page.getByText(`Selected · Method ${m.ID} · variant ${v} ·`, { exact: false })).toBeVisible();
          await expect(start).toBeEnabled();
          const posted = page.waitForRequest(request => request.url().includes("/live/browser/proxy/start?"));
          await start.click();
          const data = (await posted).postDataJSON();
          expect(data).toMatchObject({ Method: m.ID, Variant: v, Chain: [], Confirmed: true, Browser: {
            Browser: "manual", Authorized: true, Mode: mode, Baseline: false, ObservationOnly: passive,
            URL: m.ManualTargetRequired ? url : "", Interface: mode === "VPN_TUN" ? "test-tun" : mode === "VPN_PROXY" ? "lo" : "any",
            Proxy: mode === "VPN_PROXY" ? "http://127.0.0.1:19876" : "",
          } });
          if (m.ID > 5) expect(data.Browser.DecoySNI).toBe("");
        }
      }
    });
  }
});

test("Firefox shows the server's running or stopping session after reload", async ({ page }) => {
  let state = "RUNNING";
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: {
    State: state, Proxy: "http://127.0.0.1:19222", Selection: {
      Method: 13, Variant: 0, ObservationOnly: true, Mode: "VPN_TUN", Interface: "test-tun", Target: "https://example.test/",
    },
  } }));
  await page.goto("/browser-live");
  for (const current of ["RUNNING", "STOPPING"]) {
    state = current;
    await page.reload();
    await expect(page.getByText(`Proxy: ${state}`, { exact: true })).toBeVisible();
    await expect(page.getByText("Active session · Method 13 · variant 0 · observation only · VPN tunnel · test-tun · https://example.test/", { exact: true })).toBeVisible();
    await expect(page.getByLabel("Browser", { exact: true })).toBeDisabled();
    await expect(page.getByLabel("Manual method 1", { exact: true })).toHaveCount(0);
    await expect(page.getByText("19222", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Start Firefox proxy", exact: true })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Stop Firefox proxy", exact: true })).toBeEnabled({ enabled: state === "RUNNING" });
  }
});

test("a start failure stays visible across idle polls and clears on edit", async ({ page }) => {
  test.skip(process.platform !== "linux", "Linux browser adapters");
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  const message = "Local port is already in use";
  await page.route("**/api/v1/live/browser/proxy/start?*", route => route.fulfill({ status: 400, json: { error: { message } } }));
  await page.goto("/browser-live");
  await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
  await page.getByRole("button", { name: "Start Firefox proxy", exact: true }).click();
  const error = page.getByText(message, { exact: true });
  await expect(error).toBeVisible();
  for (let i = 0; i < 3; i++) await page.waitForResponse(response => response.url().includes("/live/browser/proxy/status?"));
  await expect(error).toBeVisible();
  await page.getByLabel("Manual proxy port").fill("18999");
  await expect(error).toHaveCount(0);
});
