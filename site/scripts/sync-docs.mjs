// Brings what the site publishes from elsewhere in the repository into site/,
// before every dev, build and check run. Everything it writes is gitignored:
//
// - The user and admin guides and the Browser helper privacy policy, from
//   their single source in docs/. They carry no front-matter there, because
//   the in-app viewer shows a file as it is, so the title front-matter
//   Starlight needs is added here, from each file's H1. Links are rewritten
//   for the site: one to a published doc becomes its page, any other
//   relative link becomes the file on GitHub at the release tag.
// - The release version, from release-please's manifest. At a release tag it
//   is that tag's version (the deploy workflow checks this).
// - The app's favicons, from the SPA's public/ directory.
import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, posix } from "node:path";
import { fileURLToPath } from "node:url";

const repo = "https://github.com/drzero42/nexorious";

/** The docs/ files the site publishes, and the page each becomes. */
export const publishedDocs = {
  "user-guide.md": "user-guide",
  "admin-guide.md": "admin-guide",
  "browser-helper-privacy.md": "privacy/browser-helper",
};

/**
 * The site URL for a link in a docs/ file, or the link unchanged when it is
 * not relative (an anchor on the same page, or an absolute URL).
 *
 * @param {string} target
 * @param {string} tag the release tag that links to other repository files point at
 * @returns {string}
 */
export function rewriteLink(target, tag) {
  if (target.startsWith("#") || /^[a-z][a-z0-9+.-]*:/i.test(target) || target.startsWith("/")) {
    return target;
  }
  const hashAt = target.indexOf("#");
  const path = hashAt === -1 ? target : target.slice(0, hashAt);
  const hash = hashAt === -1 ? "" : target.slice(hashAt);
  const fromRoot = posix.normalize(posix.join("docs", path));
  const docName = fromRoot.startsWith("docs/") ? fromRoot.slice("docs/".length) : null;
  if (docName !== null && docName in publishedDocs) {
    return `/${publishedDocs[docName]}/${hash}`;
  }
  return `${repo}/blob/${tag}/${fromRoot}${hash}`;
}

/**
 * A docs/ file as a Starlight page: its H1 becomes the title front-matter,
 * and its links outside fenced code blocks are rewritten with rewriteLink.
 *
 * @param {string} markdown
 * @param {string} tag
 * @returns {string}
 */
export function toPage(markdown, tag) {
  const lines = markdown.split("\n");
  const h1 = lines.findIndex((line) => line.startsWith("# "));
  if (h1 === -1) throw new Error("no H1 to take the title from");
  const title = lines[h1].slice(2).trim();
  const body = [...lines.slice(0, h1), ...lines.slice(h1 + 1)];

  let fence = null;
  const rewritten = body.map((line) => {
    const opening = line.match(/^\s*(`{3,}|~{3,})/);
    if (opening) {
      if (fence === null) fence = opening[1];
      else if (line.trim().startsWith(fence)) fence = null;
      return line;
    }
    if (fence !== null) return line;
    return line.replace(/\]\(([^)\s]+)\)/g, (_, target) => `](${rewriteLink(target, tag)})`);
  });

  return `---\ntitle: ${JSON.stringify(title)}\n---\n${rewritten.join("\n").replace(/^\n+/, "\n")}`;
}

/** The version in release-please's manifest, e.g. "0.112.0". */
export function releaseVersion(manifestJson) {
  const version = JSON.parse(manifestJson)["."];
  if (typeof version !== "string" || version === "") {
    throw new Error('no "." version in the release-please manifest');
  }
  return version;
}

function main() {
  const site = fileURLToPath(new URL("..", import.meta.url));
  const root = fileURLToPath(new URL("../..", import.meta.url));

  const version = releaseVersion(readFileSync(`${root}.github/.release-please-manifest.json`, "utf8"));
  const tag = `v${version}`;

  for (const [file, slug] of Object.entries(publishedDocs)) {
    const out = `${site}src/content/docs/${slug}.md`;
    mkdirSync(dirname(out), { recursive: true });
    writeFileSync(out, toPage(readFileSync(`${root}docs/${file}`, "utf8"), tag));
  }

  mkdirSync(`${site}src/generated`, { recursive: true });
  writeFileSync(
    `${site}src/generated/release.ts`,
    `// Written by scripts/sync-docs.mjs from release-please's manifest.\nexport const version = ${JSON.stringify(version)};\nexport const tag = ${JSON.stringify(tag)};\n`,
  );

  mkdirSync(`${site}public`, { recursive: true });
  for (const icon of ["favicon.svg", "favicon.ico", "apple-touch-icon.png"]) {
    copyFileSync(`${root}ui/frontend/public/${icon}`, `${site}public/${icon}`);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main();
