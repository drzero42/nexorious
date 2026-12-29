// Runs against the built site (npm run build first): it serves
// /.well-known/security.txt (RFC 9116), pointing reporters to GitHub's private
// vulnerability reporting. Expires is written at build time, so a deploy
// renews it; the file must never carry an email address or a key.
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const file = fileURLToPath(new URL("../dist/.well-known/security.txt", import.meta.url));

/** The file's fields, each name with the values it has. */
function fields(text) {
  const found = new Map();
  for (const line of text.split("\n")) {
    if (line.trim() === "" || line.startsWith("#")) continue;
    const at = line.indexOf(": ");
    assert.ok(at > 0, `not a field: ${JSON.stringify(line)}`);
    const name = line.slice(0, at);
    found.set(name, [...(found.get(name) ?? []), line.slice(at + 2)]);
  }
  return found;
}

test("the site serves a security.txt that sends reports to GitHub", () => {
  assert.ok(existsSync(file), "no dist/.well-known/security.txt; run npm run build first");
  const text = readFileSync(file, "utf8");
  const got = fields(text);
  assert.deepEqual(got.get("Contact"), ["https://github.com/drzero42/nexorious/security/advisories/new"]);
  assert.deepEqual(got.get("Policy"), ["https://github.com/drzero42/nexorious/blob/main/SECURITY.md"]);
  assert.deepEqual(got.get("Preferred-Languages"), ["en"]);
  assert.deepEqual(got.get("Canonical"), ["https://nexorious.org/.well-known/security.txt"]);
  assert.deepEqual(
    [...got.keys()].sort(),
    ["Canonical", "Contact", "Expires", "Policy", "Preferred-Languages"],
    "no other field (no Encryption key, no mailto: contact)",
  );
  assert.doesNotMatch(text, /mailto:|@[a-z0-9-]+\.[a-z]/i, "names an email address");
});

test("security.txt expires in the future, and less than a year after the build", () => {
  const [expires] = fields(readFileSync(file, "utf8")).get("Expires") ?? [];
  assert.match(expires ?? "", /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/, "an RFC 3339 UTC timestamp");
  const left = Date.parse(expires) - Date.now();
  const day = 24 * 60 * 60 * 1000;
  assert.ok(left > 300 * day, `expires in ${Math.round(left / day)} days; the build should give it about 11 months`);
  assert.ok(left < 365 * day, `expires in ${Math.round(left / day)} days; RFC 9116 asks for less than a year`);
});
