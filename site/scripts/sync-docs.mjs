// Brings what the site publishes from elsewhere in the repository into site/,
// before every dev, build and check run. Everything it writes is gitignored.
//
// The site builds two ways (the target is NEXORIOUS_SITE, read here and by
// astro.config.mjs): the public site at the root, from src/ (target "site",
// the default), and the help each install serves at /help/, from src-help/
// (target "help", embedded into the binary by docs/embed.go). It writes:
//
// - The user and admin guides and the Browser helper privacy policy, from
//   their single source in docs/, into the target's source directory. They
//   carry no front-matter there, so GitHub shows them as they are, and the
//   title front-matter Starlight needs is added here, from each file's H1.
//   Links are rewritten for the target: one to a published doc becomes its
//   page below the target's base path, any other relative link becomes the
//   file on GitHub at the release tag.
// - The release version, from release-please's manifest. At a release tag it
//   is that tag's version (the deploy workflow checks this).
// - The app's favicons, from the SPA's public/ directory.
import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, posix } from "node:path";
import { fileURLToPath } from "node:url";

const repo = "https://github.com/drzero42/nexorious";

/**
 * The two builds of the site: the base path each serves its pages under, and
 * its Astro source directory. The help build has its own, src-help/, with its
 * own index page and no front page or /get.
 */
export const targets = {
  site: { base: "/", srcDir: "src" },
  help: { base: "/help/", srcDir: "src-help" },
};

/** The build target NEXORIOUS_SITE names, "site" when it is unset. */
export function currentTarget(env = process.env) {
  const name = env.NEXORIOUS_SITE || "site";
  if (!(name in targets)) throw new Error(`unknown NEXORIOUS_SITE ${JSON.stringify(name)}`);
  return name;
}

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
 * @param {string} base the base path the pages are served under, ending in "/"
 * @returns {string}
 */
export function rewriteLink(target, tag, base = "/") {
  if (target.startsWith("#") || /^[a-z][a-z0-9+.-]*:/i.test(target) || target.startsWith("/")) {
    return target;
  }
  const hashAt = target.indexOf("#");
  const path = hashAt === -1 ? target : target.slice(0, hashAt);
  const hash = hashAt === -1 ? "" : target.slice(hashAt);
  const fromRoot = posix.normalize(posix.join("docs", path));
  const docName = fromRoot.startsWith("docs/") ? fromRoot.slice("docs/".length) : null;
  if (docName !== null && docName in publishedDocs) {
    return `${base}${publishedDocs[docName]}/${hash}`;
  }
  return `${repo}/blob/${tag}/${fromRoot}${hash}`;
}

/**
 * A docs/ file as a Starlight page: its H1 becomes the title front-matter,
 * and its links outside fenced code blocks are rewritten with rewriteLink.
 *
 * @param {string} markdown
 * @param {string} tag
 * @param {string} base
 * @returns {string}
 */
export function toPage(markdown, tag, base = "/") {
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
    return line.replace(/\]\(([^)\s]+)\)/g, (_, target) => `](${rewriteLink(target, tag, base)})`);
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
  const { base, srcDir } = targets[currentTarget()];

  for (const [file, slug] of Object.entries(publishedDocs)) {
    const out = `${site}${srcDir}/content/docs/${slug}.md`;
    mkdirSync(dirname(out), { recursive: true });
    writeFileSync(out, toPage(readFileSync(`${root}docs/${file}`, "utf8"), tag, base));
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
