import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const root = path.resolve(import.meta.dirname, "..");
const prettierTargets = [
  "src/**/*.{ts,tsx,css}",
  "e2e/**/*.{ts,tsx}",
  "scripts/**/*.mjs",
  "index.html",
  "package.json",
  "tsconfig.json",
  "vite.config.ts",
  "vitest.config.ts",
  "mygo.config.ts",
  "eslint.config.js",
  ".prettierrc.json",
];

const gofumpt = spawnSync("gofumpt", ["-l", "main.go", "internal", "scripts/perf"], {
  cwd: root,
  encoding: "utf8",
});
if (gofumpt.error) {
  console.error(`Unable to run gofumpt: ${gofumpt.error.message}`);
  process.exit(1);
}
if (gofumpt.status !== 0) {
  process.stderr.write(gofumpt.stderr);
  process.exit(gofumpt.status ?? 1);
}
const unformattedGo = gofumpt.stdout.trim();
if (unformattedGo) {
  console.error("Go files need gofumpt:");
  console.error(unformattedGo);
  process.exit(1);
}

const prettierBin = path.join(root, "node_modules", "prettier", "bin", "prettier.cjs");
if (!fs.existsSync(prettierBin)) {
  console.error("Prettier is not installed; run bun install first.");
  process.exit(1);
}

const prettier = spawnSync(process.execPath, [prettierBin, "--check", ...prettierTargets], {
  cwd: root,
  encoding: "utf8",
});
process.stdout.write(prettier.stdout);
process.stderr.write(prettier.stderr);
process.exit(prettier.status ?? 1);
