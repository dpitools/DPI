import { test, expect } from "@playwright/test";

test("raw TCP browser methods suggest and validate the target-length decoy SNI before start", async ({ page }) => {
  await page.route("**/api/v1/live/browser/capabilities?*", route => route.fulfill({ json: {
    BrowserLaunchError: "",
    Browsers: [{ ID: "chromium", Name: "Chromium", Integration: "CHROMIUM_CDP" }],
    Methods: [{ ID: 1, Name: "Method 1", BrowserTransport: "tcp", BrowserScheme: "https", BrowserVariants: [0], BrowserCompatible: true, BrowserPaths: ["DIRECT", "VPN_TUN"], Limitation: "Raw TCP test" }],
  } }));
  await page.route("**/api/v1/methods?*", route => route.fulfill({ json: [
    { ID: 1, Name: "Method 1", Variants: ["First variant"] },
  ] }));
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  let submitted: any;
  await page.route("**/api/v1/experiments/run?*", route => {
    submitted = route.request().postDataJSON();
    return route.fulfill({ json: { ID: "isolated-sni-test", Outcome: "INCONCLUSIVE", Live: { Pipeline: [] } } });
  });

  await page.goto("/browser-live");
  await page.getByLabel("Browser", { exact: true }).selectOption("chromium");
  const target = page.getByLabel("Authorized HTTPS test endpoint", { exact: true });
  const decoy = page.getByLabel("Decoy SNI", { exact: true });
  const start = page.getByRole("button", { name: "LIVE — browser + method + selected path", exact: true });
  await target.fill("https://example.test/");
  await expect(decoy).toHaveValue("xxxxxxx.xxxx");
  await expect(start).toBeDisabled();

  await page.getByLabel("I authorize active testing of this website", { exact: false }).check();
  await expect(start).toBeEnabled();
  await decoy.fill("short");
  await expect(page.getByText("The decoy must be exactly 12 characters", { exact: false }).first()).toBeVisible();
  await expect(start).toBeDisabled();
  await decoy.fill("example.test");
  await expect(page.getByText("The decoy must be different from the target hostname.", { exact: true }).first()).toBeVisible();
  await expect(start).toBeDisabled();

  await decoy.fill("xxxxxxx.xxxx");
  await expect(start).toBeEnabled();
  await page.getByLabel("Network path", { exact: true }).selectOption("VPN_PROXY");
  await expect(start).toBeDisabled();
  await page.getByLabel("Network path", { exact: true }).selectOption("DIRECT");
  await expect(start).toBeEnabled();
  await start.click();
  await expect.poll(() => submitted?.Method).toBe(1);
  expect(submitted.Browser.DecoySNI).toBe("xxxxxxx.xxxx");
  expect(submitted.Browser.URL).toBe("https://example.test/");
});

test("manual raw TCP methods validate the exact hostname, preserve custom SNI edits, and submit the selected method", async ({ page }) => {
  const rawMethods = [1, 2, 3, 4, 5].map(ID => ({ ID, Name: `Method ${ID}`, BrowserTransport: "tcp", BrowserScheme: "https", BrowserVariants: [0], BrowserCompatible: true, BrowserPaths: ["DIRECT", "VPN_TUN"], ManualCompatible: true, ManualTargetRequired: true, Limitation: "Owned raw TCP test" }));
  await page.route("**/api/v1/live/browser/capabilities?*", route => route.fulfill({ json: {
    ManualProxy: true, Browsers: [], Methods: rawMethods,
  } }));
  await page.route("**/api/v1/methods?*", route => route.fulfill({ json: rawMethods.map(method => ({ ...method, Variants: ["First variant"] })) }));
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  let submitted: any;
  await page.route("**/api/v1/live/browser/proxy/start?*", route => {
    submitted = route.request().postDataJSON();
    return route.fulfill({ json: { State: "RUNNING", Proxy: "http://127.0.0.1:18080" } });
  });
  await page.route("**/api/v1/live/browser/proxy/stop?*", route => route.fulfill({ json: { State: "STOPPED" } }));
  await page.goto("/browser-live");
  const method = page.getByLabel("Manual method 1", { exact: true });
  await method.selectOption("1");
  const start = page.getByRole("button", { name: "Start Firefox proxy", exact: true });
  await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
  await expect(start).toBeDisabled();
  const target = page.getByLabel("Manual raw target", { exact: true });
  const decoy = page.getByLabel("Manual decoy SNI", { exact: true });
  await target.fill("https://example.test:8443/test");
  await expect(decoy).toHaveValue("xxxxxxx.xxxx");
  await expect(start).toBeEnabled();
  for (const id of [1, 2, 3, 4, 5]) {
    await method.selectOption(String(id));
    await expect(start).toBeEnabled();
  }
  await decoy.fill("short");
  await expect(start).toBeDisabled();
  await expect(page.getByRole("alert")).toContainText("exactly 12 characters");
  await target.fill("https://another.test/path");
  await expect(decoy).toHaveValue("short");
  await page.getByRole("button", { name: "Use suggested decoy:", exact: false }).click();
  await expect(decoy).toHaveValue("xxxxxxx.xxxx");
  await expect(start).toBeEnabled();
  await start.click();
  await expect.poll(() => submitted?.Method).toBe(5);
  expect(submitted.Browser.URL).toBe("https://another.test/path");
  expect(submitted.Browser.DecoySNI).toBe("xxxxxxx.xxxx");
  expect(submitted.Browser.Baseline).toBe(false);
  await page.getByRole("button", { name: "Stop Firefox proxy", exact: true }).click();
});

test("baseline relays unchanged traffic and never requires the selected method's decoy SNI", async ({ page }) => {
  await page.route("**/api/v1/live/browser/capabilities?*", route => route.fulfill({ json: {
    BrowserLaunchError: "",
    Browsers: [{ ID: "chromium", Name: "Chromium", Integration: "CHROMIUM_CDP" }],
    Methods: [
      { ID: 1, Name: "Method 1", BrowserTransport: "tcp", BrowserScheme: "https", BrowserVariants: [0], BrowserCompatible: true, BrowserPaths: ["DIRECT", "VPN_TUN"], Limitation: "Raw TCP test" },
      { ID: 39, Name: "TLS record", BrowserTransport: "tcp", BrowserScheme: "https", BrowserVariants: [0], BrowserCompatible: true, BrowserPaths: ["DIRECT", "VPN_TUN", "VPN_PROXY"], ManualCompatible: true, Limitation: "TLS record test" },
    ],
  } }));
  await page.route("**/api/v1/methods?*", route => route.fulfill({ json: [
    { ID: 1, Name: "Method 1", Variants: ["First variant"] },
    { ID: 39, Name: "TLS record", Variants: ["First variant"] },
  ] }));
  let state = "IDLE";
  let submitted: any;
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: state } }));
  await page.route("**/api/v1/live/browser/proxy/start?*", route => {
    submitted = route.request().postDataJSON();
    state = "RUNNING";
    return route.fulfill({ json: { State: state, Proxy: "http://127.0.0.1:18080" } });
  });
  await page.route("**/api/v1/live/browser/proxy/stop?*", route => {
    state = "STOPPED";
    return route.fulfill({ json: { State: state } });
  });

  await page.goto("/browser-live");
  const method = page.getByLabel("Manual method 1", { exact: true });
  const baseline = page.getByLabel("Baseline: relay traffic unchanged", { exact: true });
  const authorize = page.getByLabel("I authorize processing my browser's test traffic with these settings.");
  const start = page.getByRole("button", { name: "Start Firefox proxy", exact: true });
  await expect(method).toHaveValue("39");
  await method.selectOption("1");
  await baseline.check();
  await authorize.check();
  await expect(page.getByText("Baseline relays traffic unchanged over your chosen path. It replaces the selected method with 37/2. Untick Baseline to test your method.", { exact: true })).toBeVisible();
  await expect(start).toBeEnabled();
  await start.click();
  await expect.poll(() => submitted?.Browser?.Baseline).toBe(true);
  expect(submitted.Method).toBe(37);
  expect(submitted.Variant).toBe(2);
  expect(submitted.Chain).toEqual([]);
  expect(submitted.Browser.DecoySNI).toBe("");
  expect(submitted.Browser.URL).toBe("");
  await page.getByRole("button", { name: "Stop Firefox proxy", exact: true }).click();
});
