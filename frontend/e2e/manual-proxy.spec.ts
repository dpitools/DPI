import { test, expect } from "@playwright/test";

test.beforeEach(async ({ page }) => {
  if (process.platform === "linux") return;
  await page.route("**/api/v1/live/browser/capabilities?*", async route => {
    const response = await route.fetch();
    const capabilities = await response.json();
    capabilities.ManualProxy = true;
    for (const method of capabilities.Methods) {
      if (![1, 38, 39, 47].includes(method.ID)) continue;
      method.BrowserCompatible = method.ManualCompatible = true;
      method.BrowserVariants = method.ID === 38 ? [1] : [0];
      method.BrowserPaths = [38, 39].includes(method.ID) ? ["DIRECT", "VPN_TUN", "VPN_PROXY"] : ["DIRECT", "VPN_TUN"];
    }
    await route.fulfill({ response, json: capabilities });
  });
});

test("manual Firefox proxy sends ordered methods and upstream, with explicit baseline", async ({ page }) => {
  // All proxy actions are mocked. This test never opens a processing listener,
  // changes networking, runs a VPN, or loads a public target.
  let state = "IDLE";
  let submitted: any;
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: state } }));
  await page.route("**/api/v1/live/browser/proxy/start?*", route => {
    submitted = route.request().postDataJSON(); state = "RUNNING";
    return route.fulfill({ json: { State: state, Proxy: "http://127.0.0.1:18080" } });
  });
  await page.route("**/api/v1/live/browser/proxy/stop?*", route => {
    state = "STOPPED"; return route.fulfill({ json: { State: state } });
  });
  await page.goto("/browser-live");
  await expect(page.getByRole("heading", { name: "Use your own Firefox through the local proxy" })).toBeVisible();
  const method = page.getByLabel("Manual method 1", { exact: true });
  await expect(method.locator("option")).toHaveCount(57);
  await page.getByLabel("Manual proxy outbound path").selectOption("VPN_PROXY");
  await page.getByLabel("Manual VPN upstream").fill("socks5://127.0.0.1:10808");
  await page.getByRole("button", { name: "Add another method", exact: true }).click();
  await page.getByRole("button", { name: "Check browser chain", exact: true }).click();
  await expect(page.getByText("Chain: COMPATIBLE.", { exact: false })).toBeVisible();
  await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
  await page.getByRole("button", { name: "Start Firefox proxy", exact: true }).click();
  await expect(page.getByText("Proxy: RUNNING", { exact: true })).toBeVisible();
  expect(submitted.Browser.Browser).toBe("manual");
  expect(submitted.Browser.Listen).toBe("127.0.0.1:18080");
  expect(submitted.Browser.Proxy).toBe("socks5://127.0.0.1:10808");
  expect(submitted.Chain).toEqual([{ Method: 39, Variant: 0 }, { Method: 38, Variant: 1 }]);
  expect(submitted.Method).toBe(37);
  expect(submitted.Variant).toBe(2);
  await page.getByRole("button", { name: "Stop Firefox proxy", exact: true }).click();
  await page.getByLabel("Baseline: relay traffic unchanged").check();
  await page.getByRole("button", { name: "Start Firefox proxy", exact: true }).click();
  await expect(page.getByText("Proxy: RUNNING", { exact: true })).toBeVisible();
  expect(submitted.Browser.Baseline).toBe(true);
  expect(submitted.Chain).toEqual([]);
  await page.getByRole("button", { name: "Stop Firefox proxy", exact: true }).click();
});

test("Firefox proxy can be stopped while its start request is still pending", async ({ page }) => {
  let state = "IDLE";
  let release!: () => void;
  const stopped = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: state } }));
  await page.route("**/api/v1/live/browser/proxy/start?*", async route => {
    state = "STARTING";
    await stopped;
    await route.fulfill({ json: { State: "STOPPED" } });
  });
  await page.route("**/api/v1/live/browser/proxy/stop?*", route => {
    state = "STOPPED"; release();
    return route.fulfill({ json: { State: state } });
  });
  await page.goto("/browser-live#firefox-local-proxy");
  await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
  await page.getByRole("button", { name: "Start Firefox proxy", exact: true }).click();
  await expect(page.getByText("Proxy: STARTING", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Stop Firefox proxy", exact: true }).click();
  await expect(page.getByText("Proxy: STOPPED", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Start Firefox proxy", exact: true })).toBeEnabled();
});

test("browser chain settings stay fixed while compatibility is being checked", async ({ page }) => {
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/api/v1/experiments/chain/compatibility?*", async route => {
    await pending;
    await route.fulfill({ json: { Status: "COMPATIBLE", ExecutionAvailable: true, Reasons: [] } });
  });
  await page.goto("/browser-live");
  await expect(page.getByLabel("Manual method 1", { exact: true }).locator("option")).toHaveCount(57);
  await page.getByRole("button", { name: "Add another method", exact: true }).click();
  await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
  await page.getByRole("button", { name: "Check browser chain", exact: true }).click();
  await expect(page.getByLabel("Manual method 1", { exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Start Firefox proxy", exact: true })).toBeDisabled();
  release();
  await expect(page.getByText("Chain: COMPATIBLE.", { exact: false })).toBeVisible();
  await expect(page.getByLabel("Manual method 1", { exact: true })).toBeEnabled();
  await page.getByLabel("Manual method 1", { exact: true }).selectOption("1");
  await expect(page.getByRole("button", { name: "Start Firefox proxy", exact: true })).toBeDisabled();
});

test("an old idle status response cannot overwrite a newly started proxy", async ({ page }) => {
  let running = false;
  let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  let started!: () => void;
  const statusStarted = new Promise<void>(resolve => { started = resolve; });
  const oldResponses: Promise<unknown>[] = [];
  await page.route("**/api/v1/live/browser/proxy/status?*", async route => {
    if (running) { await route.fulfill({ json: { State: "RUNNING" } }); return; }
    started();
    const response = pending.then(() => route.fulfill({ json: { State: "IDLE" } }));
    oldResponses.push(response);
    await response;
  });
  await page.route("**/api/v1/live/browser/proxy/start?*", route => {
    running = true;
    return route.fulfill({ json: { State: "RUNNING", Proxy: "http://127.0.0.1:18080" } });
  });
  await page.goto("/browser-live");
  await statusStarted;
  await expect(page.getByLabel("Manual method 1", { exact: true }).locator("option")).toHaveCount(57);
  await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
  await page.getByRole("button", { name: "Start Firefox proxy", exact: true }).click();
  await expect(page.getByText("Proxy: RUNNING", { exact: true })).toBeVisible();
  release();
  await Promise.all(oldResponses);
  await page.waitForTimeout(100);
  await expect(page.getByText("Proxy: RUNNING", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Stop Firefox proxy", exact: true })).toBeEnabled();
});

test("packet methods require and submit their exact authorized HTTPS target", async ({ page }) => {
  let submitted: any;
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  await page.route("**/api/v1/live/browser/proxy/start?*", route => {
    submitted = route.request().postDataJSON();
    return route.fulfill({ json: { State: "RUNNING", Proxy: "http://127.0.0.1:18080" } });
  });
  await page.goto("/browser-live");
  const method = page.getByLabel("Manual method 1", { exact: true });
  await expect(method.locator("option")).toHaveCount(57);
  await method.selectOption("47");
  await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
  const start = page.getByRole("button", { name: "Start Firefox proxy", exact: true });
  await expect(start).toBeDisabled();
  const target = page.getByLabel("Manual packet target", { exact: true });
  await expect(target).toBeVisible();
  await target.fill("http://example.test/");
  await expect(start).toBeDisabled();
  await target.fill("https://example.test:8443/test");
  await expect(start).toBeEnabled();
  await start.click();
  await expect.poll(() => submitted?.Method).toBe(47);
  expect(submitted.Browser.URL).toBe("https://example.test:8443/test");
  expect(submitted.Browser.Mode).toBe("DIRECT");
});
