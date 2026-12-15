// The helper's pages share the SPA's theme through src/tokens.css, a copy of
// the token values in ui/frontend/src/styles/globals.css: the helper ships its
// source files, so the copy cannot be generated. This test keeps it exact.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const spaCss = readFileSync(new URL("../../ui/frontend/src/styles/globals.css", import.meta.url), "utf8");
const helperCss = readFileSync(new URL("../src/tokens.css", import.meta.url), "utf8");

/**
 * The custom properties declared in the rule block that opens on the line
 * `opening` (trimmed), searching from `from`.
 *
 * @param {string} css
 * @param {string} opening
 * @param {number} [from]
 * @returns {Map<string, string>}
 */
function customProperties(css, opening, from = 0) {
  const lines = css.split("\n");
  const start = lines.findIndex((line, index) => index >= from && line.trim() === opening);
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

/** The line index of the helper's dark block, inside its `prefers-color-scheme` media query. */
const darkMedia = helperCss.split("\n").findIndex((line) => line.trim() === "@media (prefers-color-scheme: dark) {");

const spaLight = customProperties(spaCss, ":root {");
const spaDark = customProperties(spaCss, ".dark {");
const helperLight = customProperties(helperCss, ":root {");
const helperDark = customProperties(helperCss, ":root {", darkMedia);

test("the helper's light tokens are the SPA's :root values", () => {
  assert.ok(helperLight.size > 0);
  for (const [name, value] of helperLight) {
    assert.equal(value, spaLight.get(name), `${name} differs from :root in globals.css`);
  }
});

test("the helper's dark tokens are the SPA's .dark values, in a prefers-color-scheme: dark block", () => {
  assert.notEqual(darkMedia, -1, "no prefers-color-scheme: dark block");
  assert.ok(helperDark.size > 0);
  for (const [name, value] of helperDark) {
    assert.equal(value, spaDark.get(name), `${name} differs from .dark in globals.css`);
  }
});

test("every colour the helper uses in light has its dark value too", () => {
  for (const name of helperLight.keys()) {
    if (spaDark.has(name)) assert.ok(helperDark.has(name), `${name} has no dark value`);
  }
});
