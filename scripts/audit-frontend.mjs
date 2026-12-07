import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const tempDir = fs.mkdtempSync(path.join(os.tmpdir(), "projecthub-audit-"));
const npmCli =
  process.platform === "win32"
    ? path.join(path.dirname(process.execPath), "node_modules", "npm", "bin", "npm-cli.js")
    : "";
const useNpmCli = npmCli !== "" && fs.existsSync(npmCli);

function run(args) {
  if (useNpmCli) {
    return spawnSync(process.execPath, [npmCli, ...args], {
      cwd: tempDir,
      encoding: "utf8",
    });
  }
  const npm = process.platform === "win32" ? "npm.cmd" : "npm";
  return spawnSync(npm, args, {
    cwd: tempDir,
    encoding: "utf8",
    shell: process.platform === "win32",
  });
}

try {
  fs.copyFileSync(path.join(root, "package.json"), path.join(tempDir, "package.json"));

  const install = run([
    "install",
    "--package-lock-only",
    "--ignore-scripts",
    "--no-fund",
    "--no-audit",
  ]);
  if (install.status !== 0) {
    process.stderr.write(install.stderr || install.stdout || "npm install failed\n");
    process.exit(1);
  }

  const audit = run(["audit", "--registry=https://registry.npmjs.org", "--omit=dev", "--json"]);
  let report;
  try {
    report = JSON.parse(audit.stdout);
  } catch {
    process.stderr.write(audit.stderr || audit.stdout || "npm audit returned no JSON\n");
    process.exit(1);
  }

  const counts = report.metadata?.vulnerabilities ?? {};
  const high = Number(counts.high ?? 0);
  const critical = Number(counts.critical ?? 0);
  console.log(
    `npm audit (production): high=${high} critical=${critical} ` +
      `moderate=${Number(counts.moderate ?? 0)} low=${Number(counts.low ?? 0)}`,
  );
  if (high > 0 || critical > 0) {
    for (const [name, value] of Object.entries(report.vulnerabilities ?? {})) {
      if (value.severity === "high" || value.severity === "critical") {
        console.error(`- ${name}: ${value.severity}`);
      }
    }
    process.exit(1);
  }
  if (audit.status !== 0) {
    process.stderr.write(audit.stderr || "npm audit failed\n");
    process.exit(audit.status ?? 1);
  }
} finally {
  fs.rmSync(tempDir, { recursive: true, force: true });
}
