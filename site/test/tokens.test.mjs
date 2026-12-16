// The site's colours are the app's Night shelf tokens. src/styles/tokens.css
// is a copy of their values in ui/frontend/src/styles/globals.css, because the
// SPA's stylesheet pulls in Tailwind. This test keeps the copy exact.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const spaCss = readFileSync(new URL("../../ui/frontend/src/styles/globals.css", import.meta.url), "utf8");
const siteCss = readFileSync(new URL("../src/styles/tokens.css", import.meta.url), "utf8");

/**
 * The custom properties declared in the rule block that opens on the line `opening` (trimmed).
 *
 * @param {string} css
 * @param {string} opening
 * @returns {Map<string, string>}
 */
function customProperties(css, opening) {
  const lines = css.split("\n");
  const start = lines.findIndex((line) => line.trim() === opening);
  assert.notEqual(start, -1, `no "${opening}" block`);
  /** @type {Map<string, string>} */
  const declared = new Map();
  for (const line of lines.slice(start + 1)) {
    if (line.trim() === "}") return declared;
    const match = line.match(/^\s*(--[\w-]+):\s*(.+?);\s*$/);
    if (match) declared.set(match[1], match[2]);
  }
  assert.fail(`the "${opening}" block is not closed`);
}

const spaDaylight = customProperties(spaCss, ":root {");
const spaNight = customProperties(spaCss, ".dark {");
// Starlight's default theme is dark (:root) and daylight is data-theme="light".
const siteNight = customProperties(siteCss, ":root {");
const siteDaylight = customProperties(siteCss, ":root[data-theme='light'] {");

test("the site's night tokens are the SPA's .dark values", () => {
  assert.ok(siteNight.size > 0);
  for (const [name, value] of siteNight) {
    assert.equal(value, spaNight.get(name), `${name} differs from .dark in globals.css`);
  }
});

test("the site's daylight tokens are the SPA's :root values", () => {
  assert.ok(siteDaylight.size > 0);
  for (const [name, value] of siteDaylight) {
    assert.equal(value, spaDaylight.get(name), `${name} differs from :root in globals.css`);
  }
});

test("every token the site sets has a value in both themes", () => {
  assert.deepEqual([...siteNight.keys()].sort(), [...siteDaylight.keys()].sort());
});
