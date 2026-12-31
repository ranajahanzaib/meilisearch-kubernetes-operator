import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./e2e",
  use: { baseURL: "http://127.0.0.1:3100" },
  webServer: [
    {
      command: "python3 ../scripts/dashboard-fixture.py",
      url: "http://127.0.0.1:8082/api/clusters",
      reuseExistingServer: true,
    },
    {
      command:
        "VITE_DEMO=1 pnpm exec vite --host 127.0.0.1 --port 3100 --strictPort",
      url: "http://127.0.0.1:3100",
      reuseExistingServer: false,
    },
  ],
});
