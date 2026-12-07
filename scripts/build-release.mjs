import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const config = fs.readFileSync(path.join(root, "mygo.config.ts"), "utf8");
const version = config.match(/version:\s*["']([^"']+)["']/)?.[1] ?? "0.1.0";

function appendEnv(name, value) {
  const current = process.env[name]?.trim();
  return current ? `${current} ${value}` : value;
}

const mygo =
  process.platform === "win32"
    ? path.join(root, "node_modules", ".bin", "mygo.exe")
    : path.join(root, "node_modules", ".bin", "mygo");

const result = spawnSync(mygo, ["build"], {
  cwd: root,
  stdio: "inherit",
  env: {
    ...process.env,
    GOFLAGS: appendEnv("GOFLAGS", "-tags=release"),
    MYGO_LDFLAGS: appendEnv("MYGO_LDFLAGS", `-X main.version=${version}`),
  },
});

if (result.error) {
  console.error(result.error.message);
  process.exit(1);
}
process.exit(result.status ?? 1);
