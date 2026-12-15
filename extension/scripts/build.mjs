// Builds the helper for each browser: dist/<browser>/ gets every file in src/
// and manifests/<browser>.json as manifest.json, with the version from
// package.json. There is no bundler; the files shipped are the source files.
import { cpSync, readFileSync, rmSync, writeFileSync } from "node:fs";

const root = new URL("../", import.meta.url);
const { version } = JSON.parse(readFileSync(new URL("package.json", root), "utf8"));

rmSync(new URL("dist/", root), { recursive: true, force: true });

for (const browser of ["firefox", "chrome"]) {
  const out = new URL(`dist/${browser}/`, root);
  cpSync(new URL("src/", root), out, { recursive: true });

  const manifest = JSON.parse(
    readFileSync(new URL(`manifests/${browser}.json`, root), "utf8"),
  );
  writeFileSync(
    new URL("manifest.json", out),
    `${JSON.stringify({ ...manifest, version }, null, 2)}\n`,
  );
  console.log(`Built dist/${browser}/`);
}
