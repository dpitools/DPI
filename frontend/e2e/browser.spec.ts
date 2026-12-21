import { test, expect } from "@playwright/test";
import { createServer } from "node:http";
test("real browser: empty state, controlled passive capture, packet inspection, research and VPN discovery", async ({
  page,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("dialog", (d) => d.accept());
  await page.goto("/dashboard");
  await expect(page.locator("h1")).toContainText("Overview");
  await expect(page.locator(".metric").first()).toContainText("0");
  await page.screenshot({
    path: "../docs/browser-dashboard.png",
    fullPage: true,
  });
  const local = createServer((_req, res) => {
    res.writeHead(200, { "Content-Type": "text/plain" });
    res.end("MEDODPI_CONTROLLED_BROWSER_CAPTURE");
  });
  await new Promise<void>((resolve) =>
    local.listen(28994, "127.0.0.1", resolve),
  );
  try {
    await page
      .getByRole("button", { name: "New capture", exact: true })
      .click();
    await expect(page.getByRole("dialog")).toBeVisible();
    const iface = page.getByLabel("Capture interface", { exact: false });
    await expect(
      iface.locator("option").filter({ hasText: /loopback/i }),
    ).toHaveCount(1, { timeout: 10000 });
    const options = await iface.locator("option").allTextContents();
    const loop = options.find((t) => t.toLowerCase().includes("loopback"));
    expect(loop).toBeTruthy();
    await iface.selectOption({ label: loop! });
    await page.getByLabel("BPF capture filter").fill("tcp port 28994");
    await page.getByLabel("Duration (s; 0 = until stop)").fill("3");
    await page
      .getByRole("button", { name: "Start passive capture", exact: true })
      .click();
    await expect(page.locator(".capture-strip")).toBeVisible({
      timeout: 10000,
    });
    for (let i = 0; i < 3; i++)
      await page.request.get("http://127.0.0.1:28994/local-only");
    await expect(page.locator(".packet-row").first()).toBeVisible({
      timeout: 15000,
    });
    await expect(page.locator(".capture-strip")).toHaveCount(0, {
      timeout: 15000,
    });
    await page.locator(".packet-row").first().click();
    await expect(page.locator(".tree")).toContainText("TCP");
    await page.getByRole("button", { name: /Sequence number:/ }).click();
    await expect(page.locator(".hex-bytes button.highlight")).toHaveCount(4);
    await page.getByLabel("Display filter", { exact: true }).fill("tcp");
    await page.getByRole("button", { name: "Apply", exact: true }).click();
    await expect(page.locator(".packet-row").first()).toBeVisible();
    await page
      .getByLabel("Display filter", { exact: true })
      .fill("invalid_field == 123");
    await page.getByRole("button", { name: "Apply", exact: true }).click();
    await expect(page.locator(".notice.danger")).toContainText("TShark");
    await page.getByLabel("Display filter", { exact: true }).fill("tcp");
    await page.getByRole("button", { name: "Apply", exact: true }).click();
    await page.locator(".packet-row").first().click();
    await page.getByTitle("Follow TCP stream").click();
    await expect(
      page.getByRole("heading", { name: "Follow TCP stream", exact: true, level: 2 }),
    ).toBeVisible();
  } finally {
    await new Promise<void>((resolve) => local.close(() => resolve()));
  }
  await page
    .locator(".nav-item")
    .filter({ hasText: "Method registry" })
    .click();
  await expect(page.locator(".method-table tbody tr")).toHaveCount(57);
  await page
    .locator(".method-table tbody tr")
    .filter({ hasText: "Corrupted TCP checksum insertion" })
    .click();
  await page
    .getByRole("button", { name: "Run offline model trial", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "SIMULATED DIVERGENCE" }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Inspect fixture", exact: true })
    .click();
  await expect(page.locator(".packet-row")).toHaveCount(1);
  await page.locator(".packet-row").first().click();
  await expect(page.locator(".tree")).toContainText(
    "invalid or TX offload artifact",
  );
  await page.screenshot({
    path: "../docs/browser-analyzer.png",
    fullPage: true,
  });
  await page.locator(".nav-item").filter({ hasText: "VPN Manager" }).click();
  await expect(
    page.getByRole("heading", { name: "VPN Manager", exact: true }).last(),
  ).toBeVisible();
  await expect(page.locator(".provider")).toHaveCount(6, { timeout: 25000 });
  await page.screenshot({ path: "../docs/browser-vpn.png", fullPage: true });
  await expect(page.locator("body")).toContainText(
    "Process presence does not prove",
  );
  await page.locator(".tabs button").filter({ hasText: "interfaces" }).click();
  await expect(
    page.getByRole("heading", { name: "Correlated inner / outer capture" }),
  ).toBeVisible();
  await page.locator(".nav-item").filter({ hasText: "Laboratory" }).click();
  await expect(page.locator("body")).toContainText("Linux network namespaces");
  expect(errors).toEqual([]);
});
