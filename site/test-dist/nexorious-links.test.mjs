// Runs against the built site (npm run build first): every https://nexorious.org
// link in the repository outside site/ (the READMEs, the Helm chart's notes and
// values, the Compose and env examples, ...) reaches a page of the site, and a
// section on it when it names one. A renamed page or heading fails here
// instead of leaving a dead link in a release. The files holding such links are
// in the site job's path filter, so a change to one of them runs this check.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../..", import.meta.url));
const dist = fileURLToPath(new URL("../dist", import.meta.url));

/** The links to nexorious.org in each tracked file outside site/. */
function linksByFile() {
  const files = execFileSync("git", ["ls-files", "-z"], { cwd: root, encoding: "utf8" })
    .split("\0")
    .filter((file) => file !== "" && !file.startsWith("site/") && existsSync(`${root}${file}`));
  const found = new Map();
  for (const file of files) {
    const text = readFileSync(`${root}${file}`, "utf8");
    if (text.includes("\0")) continue;
    const links = [...text.matchAll(/https:\/\/nexorious\.org(?![\w.-])[^\s)"'<>`\]|]*/g)].map((m) =>
      m[0].replace(/[.,;:!?]+$/, ""),
    );
    if (links.length > 0) found.set(file, links);
  }
  return found;
}

/** Why link fails to resolve in the built site, or null when it resolves. */
function problem(link) {
  const url = new URL(link);
  if (!url.pathname.endsWith("/")) return "not a page path ending in a slash";
  const page = `${dist}${url.pathname}index.html`;
  if (!existsSync(page)) return "no such page";
  const html = readFileSync(page, "utf8");
  if (html.includes('http-equiv="refresh"')) return "a redirect, not a page";
  const hash = url.hash.slice(1);
  if (hash !== "" && !html.includes(` id="${hash}"`)) return `no section #${hash} on the page`;
  return null;
}

const found = linksByFile();

test("the build has pages to check", () => {
  assert.ok(existsSync(`${dist}/index.html`), "no dist/index.html; run npm run build first");
  assert.ok(found.size > 0, "found no nexorious.org links in the repository");
});

for (const [file, links] of found) {
  test(`every nexorious.org link in ${file} resolves`, () => {
    for (const link of links) assert.equal(problem(link), null, link);
  });
}

test("every file with a nexorious.org link is in the site job's path filter", () => {
  const workflow = readFileSync(`${root}.github/workflows/test.yaml`, "utf8");
  const line = workflow.split("\n").find((l) => /^\s*site\/\*\|/.test(l));
  assert.ok(line, "no site path filter (a case pattern starting with site/*) in test.yaml");
  const patterns = line.trim().replace(/\)$/, "").split("|");
  const matches = (file) =>
    patterns.some((p) => new RegExp(`^${p.replace(/[.+^${}()[\]\\]/g, "\\$&").replace(/\*/g, ".*")}$`).test(file));
  for (const file of found.keys()) assert.ok(matches(file), `${file} links to nexorious.org but is not in the site job's path filter`);
});

test("each guide's old one-page URL leads to the guide's index", () => {
  for (const [old, index] of [["user-guide", "/user/"], ["admin-guide", "/admin/"]]) {
    const page = `${dist}/${old}/index.html`;
    assert.ok(existsSync(page), `no /${old}/ page`);
    assert.match(readFileSync(page, "utf8"), new RegExp(`http-equiv="refresh" content="0;url=${index}"`), `/${old}/`);
  }
});
