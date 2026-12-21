import { test, expect } from "@playwright/test";

test("all four added methods run with independent variants, results and evidence", async ({
  page,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("dialog", (dialog) => dialog.accept());
  for (const id of [43, 44, 45, 46]) {
    await page.goto(`/methods/${id}`);
    await expect(page.locator(".method-hero")).toContainText(`METHOD ${id}`);
    await expect(page.locator(".research-compatibility")).toContainText(
      "Dependencies available",
    );
    await page.getByLabel("Deterministic repetitions").fill("1");
    if (id === 46)
      await page
        .getByLabel("Method control / variant", { exact: true })
        .selectOption("2");
    await page
      .getByRole("button", {
        name: "Run offline protocol analysis",
        exact: true,
      })
      .click();
    await expect(page.locator(".research-result")).toContainText(
      "Original artifacts and reproducibility hashes",
    );
    await expect(page.locator(".research-result")).toContainText(
      "Endpoint acceptance and application success were not measured",
    );
    await page
      .getByText("Method-specific measurements", { exact: true })
      .click();
    if (id === 43)
      await expect(page.locator(".research-result")).toContainText("forward");
    if (id === 44)
      await expect(page.locator(".research-result")).toContainText(
        "DeclaredQDCOUNT",
      );
    if (id === 45)
      await expect(page.locator(".research-result")).toContainText(
        "PROTOCOL_VIOLATION",
      );
    if (id === 46)
      await expect(page.locator(".research-result")).toContainText(
        "ReconstructedCrypto",
      );
  }

  await page.goto("/methods/44");
  await page
    .getByLabel("Experiment execution mode")
    .selectOption("local-endpoint");
  await page.getByLabel("DNS transport", { exact: true }).selectOption("tcp");
  await page
    .getByLabel("Method control / variant", { exact: true })
    .selectOption("1");
  await page.getByLabel("Measured endpoint trials").fill("1");
  await expect(page.locator(".research-compatibility")).toContainText(
    "Dependencies available",
  );
  await page
    .getByRole("button", {
      name: "Run controlled local endpoint test",
      exact: true,
    })
    .click();
  await expect(page.locator(".research-result")).toContainText(
    "PASS — LOCAL_ENDPOINT",
  );
  await expect(page.locator(".research-endpoint").last()).toContainText(
    "Application response validated",
  );
  await expect(page.locator(".research-result")).toContainText(
    "candidate-response.bin",
  );
  expect(errors).toEqual([]);
});
