import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";

test("api is Firefox's browser namespace when it exists", () => {
  const browser = createFakeBrowser();
  const evaluate = loadScripts(["browser-api.js"], {
    browser,
    chrome: createFakeBrowser(),
  });
  assert.equal(evaluate("api"), browser);
});

test("api falls back to Chrome's chrome namespace", () => {
  const chrome = createFakeBrowser();
  const evaluate = loadScripts(["browser-api.js"], { chrome });
  assert.equal(evaluate("api"), chrome);
});

// How later tests drive code through the fake: load the sources with a fake
// browser, act on the fake, and observe the result through the fake again.
test("code reaches the fake browser through api", async () => {
  const browser = createFakeBrowser({ manifest: { name: "Test helper" } });
  const evaluate = loadScripts(["browser-api.js"], { browser });

  await browser.storage.local.set({ greeting: "hej" });
  const stored = await /** @type {Promise<Record<string, unknown>>} */ (
    evaluate('api.storage.local.get("greeting")')
  );
  assert.deepEqual(stored, { greeting: "hej" });

  evaluate(
    "api.runtime.onInstalled.addListener(({ reason }) => `${api.runtime.getManifest().name}: ${reason}`)",
  );
  assert.deepEqual(browser.runtime.onInstalled.dispatch({ reason: "install" }), [
    "Test helper: install",
  ]);
});
