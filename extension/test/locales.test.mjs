import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

const localesDir = new URL("../src/_locales/", import.meta.url);

/** @param {string} locale */
function messageKeys(locale) {
  const catalog = JSON.parse(
    readFileSync(new URL(`${locale}/messages.json`, localesDir), "utf8"),
  );
  return Object.keys(catalog).sort();
}

test("the en and es catalogs have the same keys", () => {
  assert.deepEqual(readdirSync(localesDir).sort(), ["en", "es"]);
  assert.deepEqual(messageKeys("es"), messageKeys("en"));
});

test("every __MSG_…__ in a manifest is in the en catalog", () => {
  const keys = new Set(messageKeys("en"));
  for (const browser of ["firefox", "chrome"]) {
    const manifest = readFileSync(
      new URL(`../manifests/${browser}.json`, import.meta.url),
      "utf8",
    );
    for (const [, key] of manifest.matchAll(/__MSG_(\w+)__/g)) {
      assert.ok(keys.has(key), `${browser}.json uses ${key}, not in en/messages.json`);
    }
  }
});

test("the texts for a Handoff of a list of games speak of no sign-in being handed over", () => {
  for (const locale of ["en", "es"]) {
    const catalog = JSON.parse(readFileSync(new URL(`${locale}/messages.json`, localesDir), "utf8"));
    for (const key of ["approvalTitleGames", "approvalQuestionGames", "approvalPermissionNoteGames"]) {
      assert.doesNotMatch(catalog[key].message, /sign-in|sesión/, `${locale} ${key}`);
    }
  }
});
