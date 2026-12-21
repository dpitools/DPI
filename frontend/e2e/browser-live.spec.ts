import { test, expect } from "@playwright/test";

test("integrated browser workspace resolves all existing registry methods", async ({
  page,
}) => {
  await page.route("**/api/v1/live/browser/capabilities?*", async route => {
    const response = await route.fetch();
    const capabilities = await response.json();
    await route.fulfill({ response, json: { ...capabilities, Browsers: [{ ID: "chromium", Name: "Chromium", Integration: "CHROMIUM_CDP" }] } });
  });
  await page.goto("/browser-live");
  await expect(
    page.getByRole("heading", { name: "Live browser and VPN testing" }),
  ).toBeVisible();
  await page.getByLabel("Browser", { exact: true }).selectOption("chromium");
  const methods = page.getByLabel("Registered method", { exact: true });
  await expect(methods.locator("option")).toHaveCount(57);
  await methods.selectOption("29");
  await expect(
    page.getByText(
      "No browser-originated adapter; native mode remains available",
      { exact: true },
    ),
  ).toBeVisible();
  await expect(
    page.getByRole("button", {
      name: "LIVE — browser + method + selected path",
    }),
  ).toBeDisabled();
  await page
    .getByLabel("Network path", { exact: true })
    .selectOption("VPN_PROXY");
  await expect(
    page.getByLabel("Existing local VPN proxy", { exact: true }),
  ).toBeVisible();
  await expect(
    page.locator("header").getByRole("button", { name: "STOP experiment" }),
  ).toBeVisible();
});

test("idle startup and browser prerequisites explain disabled controls", async ({ page }) => {
  await page.route("**/api/v1/experiments/status?*", route => route.fulfill({ json: { Running: false } }));
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  await page.route("**/api/v1/live/browser/capabilities?*", route => route.fulfill({ json: {
    Methods: [{ ID: 1, Name: "Method 1", BrowserVariants: [0], BrowserCompatible: true, BrowserPaths: ["DIRECT", "VPN_TUN"], Limitation: "Raw TCP" }],
    Browsers: [{ ID: "chromium", Name: "Chromium", Integration: "CHROMIUM_CDP" }],
  } }));
  await page.goto("/browser-live");
  await expect(page.getByRole("heading", { name: "Use your own Firefox through the local proxy" })).toBeInViewport();
  await expect(page.locator("header").getByRole("button", { name: "STOP experiment" })).toBeDisabled();
  await expect(page.getByLabel("Browser", { exact: true })).toHaveValue("firefox");
  await page.getByLabel("Browser", { exact: true }).selectOption("chromium");
  await expect(page.getByText("Enter the authorized HTTPS test endpoint.", { exact: true })).toBeVisible();
  const run = page.getByRole("button", { name: "LIVE — browser + method + selected path", exact: true });
  await expect(run).toBeDisabled();
  await page.getByLabel("Authorized HTTPS test endpoint", { exact: true }).fill("https://example.test");
  await page.getByLabel("I authorize active testing of this website", { exact: false }).check();
  await expect(run).toBeEnabled();
  await page.getByLabel("Network path", { exact: true }).selectOption("VPN_TUN");
  await expect(page.getByRole("button", { name: "VPN — connect and method run", exact: true })).toBeDisabled();
  await expect(page.getByText("Select a VPN profile or enter an existing VPN tunnel interface. For a first test, choose System route.", { exact: true })).toBeVisible();
});

test("receiver methods expose browser variants and restrict VPN paths", async ({ page, request }) => {
	await request.get("/api/v1/session");
	const response = await request.get("/api/v1/live/browser/capabilities");
	expect(response.ok()).toBe(true);
	const capabilities = await response.json();
	expect(capabilities.ManualProxy).toBe(process.platform === "linux");
	for (const id of [14, 15, 16, 17, 18, 19, 23]) {
		const method = capabilities.Methods.find((item: any) => item.ID === id);
		if (!capabilities.ManualProxy) {
			expect(method).toMatchObject({ BrowserCompatible: false, ManualCompatible: false, BrowserVariants: [], BrowserPaths: [] });
			expect(method.Limitation).toContain("requires Linux");
			continue;
		}
		expect(method.BrowserCompatible).toBe(true);
		expect(method.BrowserVariants.length).toBeGreaterThan(0);
		expect(method.BrowserPaths).toEqual(["DIRECT", "VPN_TUN"]);
		expect(method.ManualCompatible).toBe(true);
		expect(method.Limitation).toContain("after reaching this host");
	}
	if (!capabilities.ManualProxy) {
		capabilities.ManualProxy = true;
		Object.assign(capabilities.Methods.find((item: any) => item.ID === 23), {
			BrowserCompatible: true, ManualCompatible: true, BrowserVariants: [0], BrowserPaths: ["DIRECT", "VPN_TUN"], Limitation: "Receiver fixture",
		});
	}
	await page.route("**/api/v1/live/browser/capabilities?*", route => route.fulfill({ json: {
		...capabilities, BrowserLaunchError: "", Browsers: [{ ID: "chromium", Name: "Chromium", Integration: "CHROMIUM_CDP" }],
	} }));
	await page.goto("/browser-live");
	await page.getByLabel("Browser", { exact: true }).selectOption("chromium");
	await page.getByLabel("Registered method", { exact: true }).selectOption("23");
	await expect(page.getByText(capabilities.Methods.find((item: any) => item.ID === 23).Limitation, { exact: true })).toBeVisible();
	await page.getByLabel("Authorized HTTPS test endpoint", { exact: true }).fill("https://example.test/");
	await page.getByLabel("I authorize active testing of this website", { exact: false }).check();
	const run = page.getByRole("button", { name: "LIVE — browser + method + selected path", exact: true });
	await expect(run).toBeEnabled();
	await page.getByLabel("Network path", { exact: true }).selectOption("VPN_PROXY");
	await expect(run).toBeDisabled();
	await page.getByLabel("Network path", { exact: true }).selectOption("VPN_TUN");
	await page.getByLabel("VPN tunnel interface", { exact: true }).fill("test-tun");
	await expect(page.getByRole("button", { name: "VPN — connect and method run", exact: true })).toBeEnabled();
	await page.getByLabel("Browser", { exact: true }).selectOption("firefox");
	await page.getByLabel("Manual method 1", { exact: true }).selectOption("23");
	await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
	const start = page.getByRole("button", { name: "Start Firefox proxy", exact: true });
	await expect(start).toBeDisabled();
	await page.getByLabel("Manual receiver target", { exact: true }).fill("https://example.test/");
	await expect(start).toBeEnabled();
	let submitted: any;
	await page.route("**/api/v1/live/browser/proxy/start?*", route => {
		submitted = route.request().postDataJSON();
		return route.fulfill({ status: 400, json: { error: { message: "Receiver test intercepted" } } });
	});
	await start.click();
	await expect.poll(() => submitted?.Method).toBe(23);
	expect(submitted.Browser.URL).toBe("https://example.test/");
	expect(submitted.Browser.Mode).toBe("DIRECT");
});

test("STOP follows backend state and waits for cancellation acknowledgement", async ({ page }) => {
  let running = false;
  let release!: () => void;
  const acknowledged = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/api/v1/experiments/status?*", route => route.fulfill({ json: { Running: running } }));
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  await page.route("**/api/v1/experiments/cancel?*", async route => {
    await acknowledged;
    running = false;
    await route.fulfill({ json: { Cancelled: true } });
  });
  await page.goto("/browser-live");
  const stop = page.locator("header").getByRole("button");
  const button = stop.filter({ hasText: "STOP experiment" });
  await expect(button).toBeDisabled();
  running = true;
  await expect(button).toBeEnabled();
  await button.click();
  await expect(page.locator("header").getByRole("button", { name: "Stopping…" })).toBeDisabled();
  release();
  await expect(button).toBeDisabled();
});

test("Firefox selection stays selected and opens its manual proxy controls", async ({ page }) => {
  await page.route("**/api/v1/live/browser/capabilities?*", route => route.fulfill({ json: {
    Methods: [
      { ID: 1, Name: "Method 1", BrowserVariants: [0], BrowserCompatible: true, BrowserPaths: ["DIRECT", "VPN_TUN"] },
      { ID: 39, Name: "Method 39", BrowserVariants: [0], BrowserCompatible: true, BrowserPaths: ["DIRECT", "VPN_TUN", "VPN_PROXY"], ManualCompatible: true },
    ],
    Browsers: [
      { ID: "chromium", Name: "Chromium", Integration: "CHROMIUM_CDP" },
      { ID: "firefox", Name: "Firefox", Integration: "MISSING_REQUIREMENTS" },
    ],
  } }));
  await page.goto("/browser-live");
  const browser = page.getByLabel("Browser", { exact: true });
  await expect(browser).toHaveValue("firefox");
  await expect(page.getByLabel("Registered method", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Use your own Firefox through the local proxy" })).toBeInViewport();
  await expect(browser).toHaveValue("firefox");
  const authorize = page.getByLabel("I authorize processing my browser's test traffic with these settings.");
  const bounds = await authorize.evaluate(input => {
    const checkbox = input.getBoundingClientRect();
    const label = input.closest("label")!.getBoundingClientRect();
    return { offset: checkbox.x - label.x, width: checkbox.width, height: label.height };
  });
  expect(bounds.offset).toBeLessThan(2);
  expect(bounds.width).toBeLessThan(24);
  expect(bounds.height).toBeLessThan(40);
  await expect(page.getByRole("button", { name: "Start Firefox proxy", exact: true })).toBeDisabled();
  await authorize.check();
  await expect(page.getByRole("button", { name: "Start Firefox proxy", exact: true })).toBeEnabled();
});

test("browser adapters use declared variants, HTTP scheme and QUIC transport", async ({ page }) => {
  const routed = ["DIRECT", "VPN_TUN"];
  const methods = [
    { ID: 6, Name: "TCP overlap", BrowserVariants: [0], BrowserPaths: routed, BrowserTransport: "tcp", BrowserScheme: "https", ManualCompatible: true },
    { ID: 24, Name: "HTTP framing", BrowserVariants: [1, 3], BrowserPaths: routed, BrowserTransport: "tcp", BrowserScheme: "http", ManualCompatible: true },
    { ID: 46, Name: "QUIC CRYPTO", BrowserVariants: [0, 1, 3], BrowserPaths: routed, BrowserTransport: "udp", BrowserScheme: "https", ManualCompatible: false },
    { ID: 51, Name: "TLS injection", BrowserVariants: [0], BrowserPaths: [...routed, "VPN_PROXY"], BrowserTransport: "tcp", BrowserScheme: "https", ManualCompatible: true, DiagnosticVariants: [0] },
  ].map(m => ({ ...m, BrowserCompatible: true, Limitation: m.Name }));
  await page.route("**/api/v1/live/browser/capabilities?*", route => route.fulfill({ json: {
    Methods: methods, Browsers: [{ ID: "chromium", Name: "Chromium", Integration: "CHROMIUM_CDP" }],
  } }));
  await page.route("**/api/v1/live/browser/proxy/status?*", route => route.fulfill({ json: { State: "IDLE" } }));
  let submitted: any;
  await page.route("**/api/v1/experiments/run?*", route => {
    submitted = route.request().postDataJSON();
    return route.fulfill({ status: 409, json: { Error: "Test intercepted browser launch" } });
  });
  await page.goto("/browser-live");
  await page.getByLabel("Browser", { exact: true }).selectOption("chromium");
  const method = page.getByLabel("Registered method", { exact: true });
  const run = page.getByRole("button", { name: "LIVE — browser + method + selected path", exact: true });
  await method.selectOption("24");
  await expect(page.getByLabel("Method variant", { exact: true })).toHaveValue("1");
  await expect(page.getByLabel("Method variant", { exact: true }).locator('option[value="0"]')).toBeDisabled();
  await page.getByLabel("Authorized HTTP test endpoint", { exact: true }).fill("https://example.test/");
  await page.getByLabel("I authorize active testing of this website", { exact: false }).check();
  await expect(run).toBeDisabled();
  await page.getByLabel("Authorized HTTP test endpoint", { exact: true }).fill("http://example.test/");
  await expect(run).toBeEnabled();
  await method.selectOption("6");
  await page.getByLabel("Authorized HTTPS test endpoint", { exact: true }).fill("https://example.test/");
  await page.getByLabel("Network path", { exact: true }).selectOption("VPN_PROXY");
  await expect(run).toBeDisabled();
  await page.getByLabel("Network path", { exact: true }).selectOption("DIRECT");
  await method.selectOption("51");
  await expect(page.getByText("This variant is a diagnostic experiment and may prevent the page from loading. Its method result is reported separately from browsing success.", { exact: true })).toBeVisible();
  await method.selectOption("46");
  await expect(run).toBeEnabled();
  await run.click();
  await expect.poll(() => submitted?.Transport).toBe("udp");
  expect(submitted.Method).toBe(46);
  expect(submitted.Browser.Mode).toBe("DIRECT");
  expect(submitted.Browser.URL).toBe("https://example.test/");
  await page.getByLabel("Browser", { exact: true }).selectOption("firefox");
  await page.getByLabel("Manual method 1", { exact: true }).selectOption("46");
  await page.getByLabel("I authorize processing my browser's test traffic with these settings.").check();
  await expect(page.getByRole("button", { name: "Start Firefox proxy", exact: true })).toBeDisabled();
  await expect(page.getByText("This method requires an automatic browser test. Select Chrome or Chromium above.", { exact: true })).toBeVisible();
});
