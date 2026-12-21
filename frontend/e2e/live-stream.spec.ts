import { test, expect } from "@playwright/test";
import { createServer, connect, type Socket } from "node:net";

test("open TCP stream follows newly captured payload and reports refresh errors", async ({
  page,
}) => {
  page.on("dialog", (dialog) => dialog.accept());
  let peer: Socket | undefined;
  const local = createServer((socket) => {
    peer = socket;
    socket.on("error", () => {});
    socket.on("data", () => {});
    socket.write("MEDODPI_STREAM_INITIAL\n");
  });
  await new Promise<void>((resolve) => local.listen(0, "127.0.0.1", resolve));
  const address = local.address();
  if (!address || typeof address === "string")
    throw Error("Missing local test port");
  let client: Socket | undefined;
  const { Token } = await (await page.request.get("/api/v1/session")).json();
  const headers = { "X-Medo-Token": Token };
  try {
    await page.goto("/analyzer");
    await page
      .getByRole("button", { name: "New capture", exact: true })
      .click();
    const iface = page.getByLabel("Capture interface", { exact: false });
    await expect(
      iface.locator("option").filter({ hasText: /loopback/i }),
    ).toHaveCount(1);
    const loop = (await iface.locator("option").allTextContents()).find(
      (text) => /loopback/i.test(text),
    );
    await iface.selectOption({ label: loop! });
    await page
      .getByLabel("BPF capture filter")
      .fill(`tcp port ${address.port}`);
    await page.getByLabel("Duration (s; 0 = until stop)").fill("0");
    await page
      .getByRole("button", { name: "Start passive capture", exact: true })
      .click();
    await expect(page.locator(".capture-strip")).toBeVisible();
    const accepted = new Promise<void>((resolve) =>
      local.once("connection", () => resolve()),
    );
    client = connect(address.port, "127.0.0.1");
    client.on("error", () => {});
    client.on("data", () => {});
    await accepted;
    // Keep one connection open and send known bytes while dumpcap starts.
    await expect
      .poll(
        async () => {
          peer!.write("MEDODPI_STREAM_INITIAL\n");
          const packets = await (
            await page.request.get("/api/v1/packets?limit=2000")
          ).json();
          return packets.Packets.some(
            (p: { DstPort: number; PayloadLength: number }) =>
              p.DstPort === client!.localPort && p.PayloadLength > 0,
          );
        },
        { timeout: 10000 },
      )
      .toBe(true);
    const packets = await (
      await page.request.get("/api/v1/packets?limit=2000")
    ).json();
    const packet = packets.Packets.find(
      (p: { SrcPort: number; DstPort: number }) =>
        p.SrcPort === client!.localPort || p.DstPort === client!.localPort,
    );
    await page.goto(`/connections/${packet.FlowID}`);
    await expect(page.locator(".stream")).toContainText([
      "MEDODPI_STREAM_INITIAL",
    ]);
    peer!.write("MEDODPI_STREAM_REFRESHED\n");
    await expect(page.locator(".stream")).toContainText(
      ["MEDODPI_STREAM_REFRESHED"],
      { timeout: 7000 },
    );

    await page.route("**/api/v1/flows/*/stream?*", (route) =>
      route.fulfill({
        status: 409,
        json: { error: { message: "Stream refresh failed" } },
      }),
    );
    peer!.write("MEDODPI_STREAM_AFTER_ERROR\n");
    await expect(page.locator(".notice.danger")).toContainText([
      "Stream refresh failed",
    ]);
    await expect(page.locator(".stream")).toHaveCount(0);
  } finally {
    client?.destroy();
    peer?.destroy();
    await page.request.post("/api/v1/capture/stop", { headers });
    await new Promise<void>((resolve) => local.close(() => resolve()));
  }
});
