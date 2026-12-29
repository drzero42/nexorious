// Runs against the built help (npm run build:help first): every link the app
// makes into the guides an install serves at /help/ reaches a page, and a
// section on it when it names one. The links come from the SPA's one list
// (ui/frontend/src/lib/help-links.ts) and from the standalone /migrate,
// /setup and database-error pages. A renamed heading fails here.
import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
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

/** @returns {string[]} every file below dir */
function files(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory() ? files(join(dir, entry.name)) : [join(dir, entry.name)],
  );
}

test("the SPA links into the help only through its list", () => {
  const src = `${root}ui/frontend/src`;
  const list = `${src}/lib/help-links.ts`;
  for (const file of files(src).filter((f) => /\.tsx?$/.test(f) && f !== list && !/\.test\.tsx?$/.test(f))) {
    assert.doesNotMatch(readFileSync(file, "utf8"), /["'`]\/help\//, `${relative(root, file)} links to /help/ itself; add the link to lib/help-links.ts`);
  }
});

test("the help has no front page, no /get and no version number", () => {
  assert.ok(!existsSync(`${dist}/get`), "the help build has /get");
  const index = readFileSync(`${dist}/index.html`, "utf8");
  assert.ok(index.includes('href="/help/user/"') && index.includes('href="/help/admin/"'), "/help/ lists both guides");
  const version = JSON.parse(readFileSync(`${root}.github/.release-please-manifest.json`, "utf8"))["."];
  // The version may appear in a link to a file on GitHub at its tag, never as text.
  for (const page of files(dist).filter((f) => f.endsWith(".html"))) {
    const text = readFileSync(page, "utf8").replace(/<[^>]*>/g, " ");
    assert.ok(!text.includes(version), `${relative(dist, page)} shows the version ${version}`);
  }
});

test("each guide's old one-page URL leads to the guide's index", () => {
  for (const [old, index] of [["user-guide", "/help/user/"], ["admin-guide", "/help/admin/"]]) {
    const page = `${dist}/${old}/index.html`;
    assert.ok(existsSync(page), `no /help/${old}/ page`);
    assert.match(readFileSync(page, "utf8"), new RegExp(`http-equiv="refresh" content="0;url=${index}"`), `/help/${old}/`);
  }
});
