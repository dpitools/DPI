import { test, expect } from "@playwright/test";

function capture(count: number, marker: number): Buffer {
  const chunks: Buffer[] = [];
  const header = Buffer.alloc(24);
  header.writeUInt32LE(0xa1b2c3d4, 0);
  header.writeUInt16LE(2, 4);
  header.writeUInt16LE(4, 6);
  header.writeUInt32LE(65535, 16);
  header.writeUInt32LE(1, 20);
  chunks.push(header);
  for (let i = 0; i < count; i++) {
    const frame = Buffer.alloc(60);
    frame.writeUInt16BE(0x0806, 12);
    frame.writeUInt16BE(1, 14);
    frame.writeUInt16BE(0x0800, 16);
    frame[18] = 6;
    frame[19] = 4;
    frame.writeUInt16BE(1, 20);
    frame[28] = 10;
    frame[29] = marker;
    frame[30] = (i >>> 8) & 255;
    frame[31] = i & 255;
    frame[38] = 10;
    frame[39] = marker;
    frame[41] = 254;
    const record = Buffer.alloc(16);
    record.writeUInt32LE(1700000000 + Math.floor(i / 1000), 0);
    record.writeUInt32LE((i % 1000) * 1000, 4);
    record.writeUInt32LE(frame.length, 8);
    record.writeUInt32LE(frame.length, 12);
    chunks.push(record, frame);
  }
  return Buffer.concat(chunks);
}
async function openCapture(
  page: import("@playwright/test").Page,
  name: string,
  bytes: Buffer,
) {
  await page.locator('input[type="file"]').first().setInputFiles({
    name,
    mimeType: "application/octet-stream",
    buffer: bytes,
  });
}

test("capture replacement, channel-scoped requests, global sorting and stale selection regressions", async ({
  page,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const requests: string[] = [];
  page.on("request", (request) => {
    if (request.url().includes("/api/v1/")) requests.push(request.url());
  });
  await page.goto("/analyzer");
  await openCapture(page, "primary-regression.pcap", capture(2105, 77));
  await expect(page.locator(".packet-row").first()).toBeVisible();
  await expect(page.locator(".pager")).toContainText("2,105");
  await expect(page.locator(".statusbar")).toContainText("2,105 retained");
  await expect(
    page.locator(".packet-row").first().locator("span").first(),
  ).toHaveText("1");
  await page.getByRole("button", { name: /No\./ }).click();
  await expect(
    page.locator(".packet-row").first().locator("span").first(),
  ).toHaveText("2105");
  await page.locator(".packet-row").first().click();
  await expect(page.locator(".tree")).toContainText("ARP");
  const firstHex = await page.locator(".hex-content").innerText();

  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/v1/packets/2104?*", async (route) => {
    await hold;
    await route.continue();
  });
  await page.locator(".packet-row").nth(1).click();
  await expect(page.locator(".hex-content")).toHaveCount(0);
  release();
  await expect(page.locator(".hex-content")).toBeVisible();
  expect(await page.locator(".hex-content").innerText()).not.toBe(firstHex);
  await page.unroute("**/api/v1/packets/2104?*");

  let releaseDissection!: () => void;
  const dissectionHold = new Promise<void>((resolve) => {
    releaseDissection = resolve;
  });
  let dissectionRequested!: () => void;
  const dissectionStarted = new Promise<void>((resolve) => {
    dissectionRequested = resolve;
  });
  let dissectionFulfilled!: () => void;
  const dissectionFinished = new Promise<void>((resolve) => {
    dissectionFulfilled = resolve;
  });
  await page.route("**/api/v1/packets/2104/dissection?*", async (route) => {
    dissectionRequested();
    await dissectionHold;
    await route.fulfill({ json: { frame: "stale packet 2104" } });
    dissectionFulfilled();
  });
  await page
    .getByRole("button", { name: "TShark details", exact: true })
    .click();
  await dissectionStarted;
  await page.locator(".packet-row").first().click();
  await expect(page.locator(".hex-content")).toBeVisible();
  releaseDissection();
  await dissectionFinished;
  await page.evaluate(
    () =>
      new Promise<void>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      ),
  );
  await expect(
    page.getByRole("button", { name: "TShark details", exact: true }),
  ).toBeEnabled();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.unroute("**/api/v1/packets/2104/dissection?*");

  const before = requests.length;
  await page.getByRole("button", { name: "Inner tunnel", exact: true }).click();
  await expect(page.locator(".packet-row")).toHaveCount(0);
  await expect(page.locator(".hex-content")).toHaveCount(0);
  await expect
    .poll(() =>
      requests
        .slice(before)
        .some(
          (url) => url.includes("/packets?") && url.includes("channel=inner"),
        ),
    )
    .toBe(true);
  expect(
    requests
      .slice(before)
      .filter((url) => /\/packets\?|\/packets\/\d/.test(url))
      .every((url) => url.includes("channel=inner")),
  ).toBe(true);
  await openCapture(page, "inner-regression.pcap", capture(2, 88));
  await expect(page.locator(".packet-row").first()).toContainText("10.88.");
  await page
    .getByRole("button", { name: "Outer transport", exact: true })
    .click();
  await expect(page.locator(".packet-row")).toHaveCount(0);
  await page
    .getByRole("button", { name: "Direct / primary", exact: true })
    .click();
  await expect(page.locator(".pager")).toContainText("2,105");
  await expect(page.locator(".packet-row").first()).toContainText("10.77.");

  await openCapture(page, "broken-regression.pcap", Buffer.from("not a pcap"));
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(page.locator(".pager")).toContainText("2,105");
  await expect(page.locator(".packet-row").first()).toContainText("10.77.");
  await page.getByLabel("Display filter", { exact: true }).fill("tcp and (");
  await page.getByRole("button", { name: "Apply", exact: true }).click();
  await expect(page.locator(".notice.danger")).toBeVisible();
  await expect(page.locator(".packet-row")).toHaveCount(0);
  await page.getByLabel("Display filter", { exact: true }).fill("arp");
  await page.getByRole("button", { name: "Apply", exact: true }).click();
  await expect(page.locator(".packet-row").first()).toBeVisible();
  expect(errors).toEqual([]);
});
