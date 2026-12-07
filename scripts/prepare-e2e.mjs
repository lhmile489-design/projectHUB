import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const dataDirs = ["e2e-data-edge", "e2e-data-chrome"].map((name) =>
  path.join(root, "test-results", name),
);
for (const dataDir of dataDirs) {
  fs.rmSync(dataDir, { recursive: true, force: true });
  fs.mkdirSync(dataDir, { recursive: true });
}
console.log(`Prepared isolated e2e data directories: ${dataDirs.join(", ")}`);
