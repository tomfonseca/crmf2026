import { defineConfig, devices } from "@playwright/test";
export default defineConfig({
  testDir: "./e2e",
  fullyParallel: false,
  // Bound concurrent Chromium/Vite cold starts on local Windows runners.
  workers: 2,
  reporter: "list",
  use: {
    baseURL: "http://127.0.0.1:5175",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    channel: process.env.PLAYWRIGHT_CHANNEL,
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      command:
        "pnpm --filter @crmf/dash dev --host 127.0.0.1 --port 5178 --strictPort",
      url: "http://127.0.0.1:5178",
      env: { VITE_DASH_DEMO: "false" },
      reuseExistingServer: !process.env.CI,
      timeout: 60000,
    },
    {
      command:
        "pnpm --filter @crmf/dash dev --host 127.0.0.1 --port 5175 --strictPort",
      url: "http://127.0.0.1:5175",
      env: { VITE_DASH_DEMO: "true" },
      reuseExistingServer: !process.env.CI,
      timeout: 60000,
    },
    {
      command:
        "pnpm --filter @crmf/hq dev --host 127.0.0.1 --port 5177 --strictPort",
      url: "http://127.0.0.1:5177",
      reuseExistingServer: !process.env.CI,
      timeout: 60000,
    },
  ],
});
