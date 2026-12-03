import { defineConfig } from "vitest/config";
export default defineConfig({
  test: {
    environment: "jsdom",
    // Bound jsdom contention on Windows; keep Vitest CLI/env overrides available.
    maxWorkers: process.env.VITEST_MAX_WORKERS ? undefined : 1,
    include: [
      "apps/**/*.test.ts",
      "apps/**/*.test.tsx",
      "packages/**/*.test.ts",
      "packages/**/*.test.tsx",
    ],
    setupFiles: ["./test/setup.ts"],
  },
});
