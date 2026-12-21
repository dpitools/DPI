import { test, expect } from "@playwright/test";

test("Method 1 client workspace keeps live activation separate from offline evidence", async ({
  page,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto("/methods/1");
  await expect(
    page.getByRole("heading", {
      name: "Method 1 — client live experiment",
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Run live profile A", exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByText("Live mode is disabled.", { exact: false }),
  ).toBeVisible();
  const resultPromise = page.waitForResponse(
    (r) =>
      r.url().includes("/method01/simulate") && r.request().method() === "POST",
  );
  await page
    .getByRole("button", { name: "Run offline scenario C", exact: true })
    .click();
  const response = await resultPromise;
  expect(response.ok()).toBeTruthy();
  const simulated = await response.json();
  expect(simulated.Simulation.Evidence).toContain("SIMULATED");
  expect(simulated.Simulation.Experimental.Classification).toBe(
    "OUTSIDE_WINDOW",
  );
  await expect(
    page.getByRole("link", { name: "Synthetic PCAP", exact: true }),
  ).toBeVisible();
  const client = page.getByLabel("Client capture", { exact: true });
  await expect(
    client.locator(`option[value="${simulated.CaptureID}"]`),
  ).toHaveCount(1);
  await client.selectOption(simulated.CaptureID);
  await expect(
    page.getByText("INSUFFICIENT_STATE: 2", { exact: true }),
  ).toBeVisible();
  await page
    .getByLabel("Server capture", { exact: true })
    .selectOption(simulated.CaptureID);
  const clientFlow = page.getByLabel("Client flow", { exact: true });
  const serverFlow = page.getByLabel("Server flow", { exact: true });
  await expect(clientFlow.locator("option")).toHaveCount(2);
  await expect(serverFlow.locator("option")).toHaveCount(2);
  await clientFlow.selectOption({ index: 1 });
  await serverFlow.selectOption({ index: 1 });
  const comparePromise = page.waitForResponse(
    (r) =>
      r.url().includes("/method01/compare") && r.request().method() === "POST",
  );
  await page
    .getByRole("button", { name: "Compare selected flows", exact: true })
    .click();
  const comparison = await (await comparePromise).json();
  expect(comparison.Matched).toBe(2);
  expect(comparison.Evidence).toContain("UNVERIFIED");
  await expect(page.getByRole("button", { name: "Export comparison JSON", exact: true })).toBeVisible();
  await page.getByLabel("Client flow", { exact: true }).selectOption("");
  await expect(page.getByRole("button", { name: "Export comparison JSON", exact: true })).toHaveCount(0);
  await clientFlow.selectOption({ index: 1 });
  let comparisonStarted!: () => void;
  let releaseComparison!: () => void;
  let comparisonFinished!: () => void;
  const pendingComparison = new Promise<void>(resolve => { comparisonStarted = resolve; });
  const heldComparison = new Promise<void>(resolve => { releaseComparison = resolve; });
  const finishedComparison = new Promise<void>(resolve => { comparisonFinished = resolve; });
  await page.route("**/api/v1/method01/compare?*", async route => {
    comparisonStarted();
    await heldComparison;
    await route.fulfill({ json: comparison });
    comparisonFinished();
  });
  await page.getByRole("button", { name: "Compare selected flows", exact: true }).click();
  await pendingComparison;
  await page.getByLabel("Server capture", { exact: true }).selectOption("");
  releaseComparison();
  await finishedComparison;
  await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(page.getByRole("button", { name: "Export comparison JSON", exact: true })).toHaveCount(0);
  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: "Synthetic PCAP", exact: true }).click();
  expect((await download).suggestedFilename()).toContain("simulation.pcap");
  expect(errors).toEqual([]);
});

test("Method 1 imports select their saved archive and clear stale analysis", async ({
  page,
}) => {
  await page.goto("/methods/1");
  await expect(
    page.getByRole("heading", {
      name: "Method 1 — client live experiment",
      exact: true,
    }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Run offline scenario C", exact: true })
    .click();
  const downloadLink = page.getByRole("link", {
    name: "Synthetic PCAP",
    exact: true,
  });
  await expect(downloadLink).toBeVisible();
  const capture = await page.request.get(
    (await downloadLink.getAttribute("href"))!,
  );
  expect(capture.ok()).toBe(true);
  const saved = page.waitForResponse(
    (response) =>
      response.url().includes("/files/open") &&
      response.request().method() === "POST",
  );
  await page.getByLabel("Import client PCAP", { exact: true }).setInputFiles({
    name: "method01-import.pcap",
    mimeType: "application/octet-stream",
    buffer: await capture.body(),
  });
  const imported = await (await saved).json();
  expect(imported.FileID).toBeTruthy();
  const client = page.getByLabel("Client capture", { exact: true });
  await expect(client).toHaveValue(imported.FileID);
  await expect(
    page.getByText("INSUFFICIENT_STATE: 2", { exact: true }),
  ).toBeVisible();
  await client.selectOption("");
  await expect(
    page.getByLabel("Client flow", { exact: true }).locator("option"),
  ).toHaveCount(1);
  await expect(
    page.getByText("INSUFFICIENT_STATE: 2", { exact: true }),
  ).toHaveCount(0);

  let started!: () => void;
  let release!: () => void;
  let completed!: () => void;
  const analyzing = new Promise<void>((resolve) => {
    started = resolve;
  });
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  const finished = new Promise<void>((resolve) => {
    completed = resolve;
  });
  await page.route("**/api/v1/method01/analyze?*", async (route) => {
    const response = await route.fetch();
    started();
    await held;
    await route.fulfill({ response });
    completed();
  });
  await client.selectOption(imported.FileID);
  await analyzing;
  await client.selectOption("");
  release();
  await finished;
  await page.evaluate(
    () =>
      new Promise<void>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      ),
  );
  await expect(
    page.getByText("INSUFFICIENT_STATE: 2", { exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByLabel("Client flow", { exact: true }).locator("option"),
  ).toHaveCount(1);
});
