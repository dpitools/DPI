import { test, expect } from "@playwright/test";

test("transport Stop stays available until cleanup completes", async ({
  page,
}) => {
  // Exercise control states with mocked transport endpoints; never install
  // NFQUEUE rules or start, stop, or connect an actual VPN in this test.
  let state = "";
  let ended = "0001-01-01T00:00:00Z";
  let stopped = 0;
  const status = () => ({
    ID: state ? "owned-test-queue" : "",
    State: state,
    Ended: ended,
    Target: "test.example",
    ResolvedIP: "192.0.2.1",
    Port: 443,
    Method: 3,
    Variant: 0,
    PacketsSeen: 1,
    CandidatesTransmitted: 1,
  });
  await page.route("**/api/v1/vpn/transport/status?*", (route) =>
    route.fulfill({ json: status() }),
  );
  await page.route("**/api/v1/vpn/transport/stop?*", async (route) => {
    stopped++;
    ended = "2026-12-09T12:00:00Z";
    await route.fulfill({ json: status() });
  });
  page.on("dialog", (dialog) => dialog.accept());
  await page.goto("/vpn");
  await page
    .getByRole("button", { name: "transport test", exact: true })
    .click();
  const stop = page.getByRole("button", {
    name: "Stop transport test",
    exact: true,
  });
  const refresh = page.getByRole("button", {
    name: "Refresh status",
    exact: true,
  });
  await refresh.click();
  await expect(stop).toBeDisabled();
  for (const observed of [
    "FAILED",
    "CONTROL_PACKET_OBSERVED_ORIGINAL_ACCEPTED",
    "CANDIDATE_TRANSMITTED_ORIGINAL_ACCEPTED",
  ]) {
    state = observed;
    ended = "0001-01-01T00:00:00Z";
    await refresh.click();
    await expect(stop).toBeEnabled();
    await stop.click();
    await expect(stop).toBeDisabled();
  }
  expect(stopped).toBe(3);
});
