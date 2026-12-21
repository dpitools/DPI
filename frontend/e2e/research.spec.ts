import { test, expect } from "@playwright/test";

test("expanded research catalogue, parser comparisons, authenticated QUIC evidence and measured local TLS", async ({
  page,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("dialog", (dialog) => dialog.accept());
  await page.goto("/methods");
  await expect(page.locator(".method-table tbody tr")).toHaveCount(57);
  await page
    .getByLabel("Filter methods by protocol", { exact: true })
    .selectOption("DNS");
  await expect(page.locator(".method-table tbody tr")).toHaveCount(4);
  await expect(page.locator(".method-table")).toContainText(
    "Deep DNS Compression-Pointer Chain",
  );
  await page
    .getByLabel("Filter methods by protocol", { exact: true })
    .selectOption("all");
  await page.getByLabel("Search methods", { exact: true }).fill("Punycode");
  await expect(page.locator(".method-table tbody tr")).toHaveCount(1);
  await page.locator(".method-table tbody tr").click();
  await expect(page.locator(".method-hero h2")).toContainText("Punycode");
  await expect(page.locator(".research-compatibility")).toContainText(
    "Dependencies available",
  );

  await page.goto("/methods/31");
  await page.getByLabel("Deterministic repetitions").fill("1");
  await page
    .getByRole("button", { name: "Run offline protocol analysis", exact: true })
    .click();
  await expect(page.locator(".research-result")).toContainText(
    "Original artifacts and reproducibility hashes",
    { timeout: 15000 },
  );
  await expect(page.locator(".research-result")).toContainText(
    "Endpoint acceptance and application success were not measured",
  );
  await expect(page.locator(".research-comparison").first()).toBeVisible();
  const downloadPromise = page.waitForEvent("download");
  await page.locator(".research-result a[download]").first().click();
  expect((await downloadPromise).suggestedFilename()).toBeTruthy();

  await page.goto("/methods/42");
  await expect(page.getByLabel("Experiment execution mode")).toHaveValue(
    "local-endpoint",
  );
  await expect(page.locator(".research-compatibility")).toContainText(
    "Dependencies available",
  );
  await page.getByLabel("Measured endpoint trials").fill("1");
  await page
    .getByRole("button", {
      name: "Run controlled local endpoint test",
      exact: true,
    })
    .click();
  await expect(page.locator(".research-migration")).toContainText(
    "Measured QUIC migration",
    { timeout: 15000 },
  );
  await expect(page.locator(".research-migration dd")).toHaveText([
    "true",
    "true",
    "true",
    "true",
  ]);
  await expect(page.locator(".research-result")).toContainText(
    "PASS \u2014 LOCAL_ENDPOINT",
  );
  await expect(page.locator(".research-quic-paths")).toContainText(
    "Passive QUIC connection and path observations",
  );
  await expect(page.locator(".research-quic-paths")).toContainText(
    "LOCAL_ENDPOINT_AVAILABLE",
  );

  await page.goto("/parser-comparison");
  await page
    .getByRole("button", {
      name: "Compare parser interpretations",
      exact: true,
    })
    .click();
  await expect(
    page.locator(".research-differences tbody tr").first(),
  ).toBeVisible();
  await expect(page.locator(".research-comparison")).toContainText(
    "exact differences",
  );
  await page
    .getByLabel("Research protocol", { exact: true })
    .selectOption("DNS");
  await page
    .getByLabel("Input encoding", { exact: true })
    .selectOption("base64");
  const dns = Buffer.from(
    "123401000001000000000000076578616d706c6504746573740000010001",
    "hex",
  ).toString("base64");
  await page.getByLabel("Original test artifact", { exact: true }).fill(dns);
  await page
    .getByRole("button", {
      name: "Compare parser interpretations",
      exact: true,
    })
    .click();
  await expect(page.locator(".research-parser-grid > .card")).toHaveCount(3);
  await page
    .getByText("Original parsed fields", { exact: true })
    .first()
    .click();
  await expect(page.locator(".research-parser-grid")).toContainText(
    "example.test",
  );

  await page.goto("/methods/37");
  await page
    .getByLabel("Experiment execution mode")
    .selectOption("local-endpoint");
  await page.getByLabel("Measured endpoint trials").fill("1");
  await page
    .getByRole("button", {
      name: "Run controlled local endpoint test",
      exact: true,
    })
    .click();
  await expect(page.locator(".research-endpoint")).toHaveCount(2, {
    timeout: 15000,
  });
  await expect(page.locator(".research-endpoint").last()).toContainText(
    "Application response validated",
  );
  await expect(page.locator(".research-endpoint").last()).toContainText("true");
  await expect(page.locator(".research-result")).toContainText(
    "Original artifacts and reproducibility hashes",
  );

  await page.goto("/evidence");
  await expect(page.locator(".research-evidence").first()).toBeVisible();
  await page.getByLabel("Search research evidence").fill("RFC9001");
  await expect(page.locator(".research-evidence").first()).toBeVisible();
  await page.goto("/dependencies");
  await expect(page.locator("body")).toContainText(
    "Disposable loopback migration adapter",
  );
  await expect(page.locator("body")).toContainText("UNAVAILABLE");
  expect(errors).toEqual([]);
});
