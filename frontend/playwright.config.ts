import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./e2e",
  timeout: 60000,
  workers: 1,
  reporter: [
    ["list"],
    ["json", { outputFile: "../docs/browser-test-results.json" }],
  ],
  use: {
    baseURL: process.env.MEDODPI_TEST_URL || "http://127.0.0.1:18788",
    headless: true,
    viewport: { width: 1440, height: 1000 },
    launchOptions: {
      executablePath: process.env.MEDODPI_BROWSER || undefined,
    },
    trace: "retain-on-failure",
  },
  outputDir: "../testdata/browser-artifacts",
});
