import { defineConfig } from "@playwright/test";

const server = (port: number, dataDir: string) => ({
  command: "go run -tags release . --headless",
  cwd: "..",
  url: `http://127.0.0.1:${port}/api/health`,
  timeout: 120_000,
  reuseExistingServer: false,
  env: {
    PORT: String(port),
    DATA_DIR: `test-results/${dataDir}`,
  },
});

export default defineConfig({
  testDir: ".",
  timeout: 30_000,
  fullyParallel: false,
  workers: 1,
  reporter: "list",
  use: {
    viewport: { width: 1440, height: 900 },
    trace: "retain-on-failure",
  },
  projects: [
    {
      name: "edge",
      use: { channel: "msedge", baseURL: "http://127.0.0.1:18080" },
    },
    {
      name: "chrome",
      use: { channel: "chrome", baseURL: "http://127.0.0.1:18081" },
    },
  ],
  webServer: [server(18080, "e2e-data-edge"), server(18081, "e2e-data-chrome")],
});
