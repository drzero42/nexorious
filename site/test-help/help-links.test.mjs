// Runs against the built help (npm run build:help first): every link the app
// makes into the guides an install serves at /help/ reaches a page, and a
// section on it when it names one. The links come from the SPA's one list
// (ui/frontend/src/lib/help-links.ts) and from the standalone /migrate,
// /setup and database-error pages. A renamed heading fails here.
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

import { helpLinks } from "../../ui/frontend/src/lib/help-links.ts";

const root = fileURLToPath(new URL("../..", import.meta.url));
const dist = `${root}docs/dist`;

const standalonePages = ["ui/migrate/index.html", "ui/setup/index.html", "ui/db-error/index.html"];

/** The /help/ links in a standalone page's href attributes. */
function linksIn(file) {
  const html = readFileSync(`${root}${file}`, "utf8");
  return [...html.matchAll(/href="(\/help\/[^"]*)"/g)].map((m) => m[1]);
}

/** Why link fails to resolve in the built help, or null when it resolves. */
function problem(link) {
  const [path, hash] = link.split("#");
  if (!path.startsWith("/help/") || !path.endsWith("/")) {
    return "not a /help/ page path ending in a slash";
  }
  const page = `${dist}${path.slice("/help".length)}index.html`;
  if (!existsSync(page)) return "no such page";
  if (hash !== undefined && !readFileSync(page, "utf8").includes(` id="${hash}"`)) {
    return `no section #${hash} on the page`;
  }
  return null;
}

test("the build has the help pages", () => {
  assert.ok(existsSync(`${dist}/index.html`), "no docs/dist/index.html; run npm run build:help first");
});

test("every link in the SPA's help-link list resolves", () => {
  const links = Object.values(helpLinks);
  assert.ok(links.length > 0);
  for (const link of links) assert.equal(problem(link), null, link);
});

for (const file of standalonePages) {
  test(`every help link on ${file} resolves`, () => {
    const links = linksIn(file);
    assert.ok(links.length > 0, `${file} links to no help section`);
    for (const link of links) assert.equal(problem(link), null, link);
  });
}

test("the help has no front page, no /get and no version number", () => {
  assert.ok(!existsSync(`${dist}/get`), "the help build has /get");
  const index = readFileSync(`${dist}/index.html`, "utf8");
  assert.ok(index.includes('href="/help/user-guide/"') && index.includes('href="/help/admin-guide/"'), "/help/ lists both guides");
  const version = JSON.parse(readFileSync(`${root}.github/.release-please-manifest.json`, "utf8"))["."];
  // The version may appear in a link to a file on GitHub at its tag, never as text.
  const text = index.replace(/<[^>]*>/g, " ");
  assert.ok(!text.includes(version), `/help/ shows the version ${version}`);
});
