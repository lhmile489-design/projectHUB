import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    include: ["src/**/*.test.{ts,tsx}"],
    exclude: ["docs/**", "spikes/**", "node_modules/**", "dist/**", "build/**"],
  },
});
