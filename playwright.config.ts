import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  timeout: 30_000,
  use: { baseURL: "http://localhost:5174", trace: "on-first-retry" },
  webServer: [
    { command: "pnpm dev:storefront", url: "http://localhost:5173", reuseExistingServer: true },
    { command: "pnpm dev:admin", url: "http://localhost:5174", reuseExistingServer: true },
  ],
});
