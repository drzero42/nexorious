// Runs against the built site (npm run build first): it loads nothing from
// another origin and sets no cookies. Links a visitor follows (<a href>) may
// point anywhere; everything the browser fetches by itself must be the
// site's own.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { extname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const dist = fileURLToPath(new URL("../dist", import.meta.url));

/** @returns {string[]} */
function files(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory() ? files(join(dir, entry.name)) : [join(dir, entry.name)],
  );
}

const built = files(dist);
const read = (/** @type {string} */ ext) =>
  built.filter((file) => extname(file) === ext).map((file) => ({ file, text: readFileSync(file, "utf8") }));

/** Fetched URLs in a page: every src, srcset and poster, and the href of a <link>. */
function fetchedUrls(html) {
  const urls = [];
  for (const [tag] of html.matchAll(/<[a-z][^>]*>/gi)) {
    for (const [, , value] of tag.matchAll(/\s(src|srcset|poster|data)\s*=\s*["']([^"']*)["']/gi)) {
      urls.push(...value.split(",").map((part) => part.trim().split(/\s+/)[0]));
    }
    if (/^<link\b/i.test(tag)) {
      const rel = tag.match(/\srel\s*=\s*["']([^"']*)["']/i)?.[1] ?? "";
      const href = tag.match(/\shref\s*=\s*["']([^"']*)["']/i)?.[1];
      // canonical, alternate and sitemap links are metadata, not requests.
      if (href && !/^(canonical|alternate|sitemap)$/i.test(rel)) urls.push(href);
    }
  }
  return urls;
}

const otherOrigin = (/** @type {string} */ url) => /^(https?:)?\/\//i.test(url);

test("the build has pages to check", () => {
  assert.ok(read(".html").length > 0, "no HTML in dist/; run npm run build first");
});

test("no page loads anything from another origin", () => {
  for (const { file, text } of read(".html")) {
    const foreign = fetchedUrls(text).filter(otherOrigin);
    assert.deepEqual(foreign, [], `${file} loads from another origin`);
  }
});

test("no stylesheet loads anything from another origin", () => {
  for (const { file, text } of [...read(".css"), ...read(".html")]) {
    const foreign = [...text.matchAll(/(?:url\(|@import\s+)\s*["']?((?:https?:)?\/\/[^"')\s]+)/gi)].map((m) => m[1]);
    assert.deepEqual(foreign, [], `${file} loads from another origin`);
  }
});

test("no script sets a cookie", () => {
  for (const { file, text } of [...read(".js"), ...read(".mjs"), ...read(".html")]) {
    assert.doesNotMatch(text, /document\.cookie|cookieStore/, `${file} touches cookies`);
  }
});
