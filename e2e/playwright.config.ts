import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./tests",
  timeout: 30_000,
  fullyParallel: false,
  workers: 1,
  use: {
    baseURL: "http://127.0.0.1:4179",
    headless: true,
  },
  webServer: {
    command: "go run ../cmd/loom graph --host 127.0.0.1 --port 4179 --no-open --root ..",
    url: "http://127.0.0.1:4179/api/graph",
    reuseExistingServer: true,
    timeout: 30_000,
  },
});
