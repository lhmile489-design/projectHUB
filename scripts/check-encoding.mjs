import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const root = path.resolve(import.meta.dirname, "..");
const skippedDirectories = new Set([
  ".git",
  ".mygo",
  ".playwright-mcp",
  "build",
  "dist",
  "node_modules",
  "spikes",
  "test-results",
]);
const skippedBinaryExtensions = new Set([
  ".avif",
  ".bmp",
  ".db",
  ".dll",
  ".exe",
  ".gif",
  ".ico",
  ".jpeg",
  ".jpg",
  ".pdf",
  ".png",
  ".sqlite",
  ".sqlite-shm",
  ".sqlite-wal",
  ".syso",
  ".webp",
  ".woff",
  ".woff2",
  ".zip",
]);
const problems = [];
let checked = 0;

function walk(directory) {
  for (const entry of fs.readdirSync(directory, { withFileTypes: true })) {
    const absolute = path.join(directory, entry.name);
    const relative = path.relative(root, absolute).split(path.sep).join("/");

    if (entry.isDirectory()) {
      if (skippedDirectories.has(entry.name) || relative === "docs/demo") {
        continue;
      }
      walk(absolute);
      continue;
    }

    if (!entry.isFile()) {
      continue;
    }

    const extension = path.extname(entry.name).toLowerCase();
    if (skippedBinaryExtensions.has(extension)) {
      continue;
    }

    checked += 1;
    const bytes = fs.readFileSync(absolute);
    if (bytes.length >= 3 && bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf) {
      problems.push(`${relative}: UTF-8 BOM`);
      continue;
    }

    let text;
    try {
      text = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
    } catch {
      problems.push(`${relative}: not valid UTF-8`);
      continue;
    }

    if (text.includes(String.fromCharCode(0xfffd))) {
      problems.push(`${relative}: contains U+FFFD`);
    }
  }
}

walk(root);

if (problems.length > 0) {
  console.error("Encoding check failed:");
  for (const problem of problems) {
    console.error(`- ${problem}`);
  }
  process.exitCode = 1;
} else {
  console.log(`Encoding check passed (${checked} text files).`);
}
