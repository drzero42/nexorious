// Runs web-ext lint on the Firefox build and fails on any error, warning or
// notice: web-ext's own flags can fail only on errors and warnings.
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const run = spawnSync(
  "npx",
  ["--no-install", "web-ext", "lint", "--source-dir", "dist/firefox", "--output", "json", "--boring"],
  { cwd: root, encoding: "utf8" },
);
if (run.error) throw run.error;

/** @type {{ summary: Record<string, number>, errors: Message[], warnings: Message[], notices: Message[] }} */
let report;
try {
  report = JSON.parse(run.stdout);
} catch {
  process.stderr.write(run.stdout + run.stderr);
  process.exit(1);
}

/** @typedef {{ code: string, message: string, file?: string, line?: number }} Message */
for (const kind of /** @type {const} */ (["errors", "warnings", "notices"])) {
  for (const { code, message, file, line } of report[kind]) {
    const where = file ? ` (${file}${line ? `:${line}` : ""})` : "";
    console.log(`${kind.slice(0, -1)} ${code}: ${message}${where}`);
  }
}
const { errors, warnings, notices } = report.summary;
console.log(`web-ext lint: ${errors} errors, ${warnings} warnings, ${notices} notices`);
process.exit(errors + warnings + notices === 0 ? 0 : 1);
