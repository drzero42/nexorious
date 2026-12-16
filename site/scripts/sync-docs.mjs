// Brings what the site publishes from elsewhere in the repository into site/,
// before every dev, build and check run. Everything it writes is gitignored.
//
// The site builds two ways (the target is NEXORIOUS_SITE, read here and by
// astro.config.mjs): the public site at the root, from src/ (target "site",
// the default), and the help each install serves at /help/, from src-help/
// (target "help", embedded into the binary by docs/embed.go). It writes:
//
// - The user and admin guides, one page per Markdown file in docs/user/ and
//   docs/admin/, and the Browser helper privacy policy, from their single
//   source in docs/, into the target's source directory. The title
//   front-matter Starlight needs is added here, from each file's H1, to the
//   front-matter the file carries (a guide page's sidebar order). Links are
//   rewritten for the target: one to a published doc becomes its page below
//   the target's base path, any other relative link becomes the file on
//   GitHub at the release tag.
// - The release version, from release-please's manifest. At a release tag it
//   is that tag's version (the deploy workflow checks this).
// - The app's favicons, from the SPA's public/ directory.
import { copyFileSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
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

/** The folders in docs/ holding the guides: each Markdown file is a page. */
export const guideFolders = ["user", "admin"];

/** The single docs/ files the site publishes, and the page each becomes. */
const singleDocs = {
  "browser-helper-privacy.md": "privacy/browser-helper",
};

/**
 * The page a docs/ file becomes, or null when the site does not publish it.
 * A guide page's slug is its path below docs/ without ".md", and a guide's
 * index.md is the guide itself (user/index.md is "user").
 *
 * @param {string} docName the file's path below docs/
 * @returns {string | null}
 */
export function pageSlug(docName) {
  if (docName in singleDocs) return singleDocs[docName];
  const [folder, ...rest] = docName.split("/");
  if (!guideFolders.includes(folder) || rest.length === 0 || !docName.endsWith(".md")) return null;
  const slug = docName.slice(0, -".md".length);
  return slug.endsWith("/index") ? slug.slice(0, -"/index".length) : slug;
}

/**
 * The site URL for a link in a docs/ file, or the link unchanged when it is
 * not relative (an anchor on the same page, or an absolute URL).
 *
 * @param {string} target
 * @param {{ tag: string, base?: string, file: string }} opts the release tag
 *   that links to other repository files point at, the base path the pages are
 *   served under (ending in "/"), and the linking file's path below docs/
 * @returns {string}
 */
export function rewriteLink(target, { tag, base = "/", file }) {
  if (target.startsWith("#") || /^[a-z][a-z0-9+.-]*:/i.test(target) || target.startsWith("/")) {
    return target;
  }
  const hashAt = target.indexOf("#");
  const path = hashAt === -1 ? target : target.slice(0, hashAt);
  const hash = hashAt === -1 ? "" : target.slice(hashAt);
  const fromRoot = posix.normalize(posix.join("docs", posix.dirname(file), path));
  const slug = fromRoot.startsWith("docs/") ? pageSlug(fromRoot.slice("docs/".length)) : null;
  if (slug !== null) {
    return `${base}${slug}/${hash}`;
  }
  const kind = path.endsWith("/") ? "tree" : "blob";
  return `${repo}/${kind}/${tag}/${fromRoot}${hash}`;
}

/**
 * A docs/ file as a Starlight page: its H1 becomes the title front-matter,
 * joining any front-matter the file has, and its links outside fenced code
 * blocks are rewritten with rewriteLink.
 *
 * @param {string} markdown
 * @param {{ tag: string, base?: string, file: string }} opts as for rewriteLink
 * @returns {string}
 */
export function toPage(markdown, opts) {
  let frontMatter = "";
  let text = markdown;
  const fm = markdown.match(/^---\n([\s\S]*?\n)?---\n/);
  if (fm) {
    frontMatter = fm[1] ?? "";
    text = markdown.slice(fm[0].length);
  }
  const lines = text.split("\n");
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
    return line.replace(/\]\(([^)\s]+)\)/g, (_, target) => `](${rewriteLink(target, opts)})`);
  });

  return `---\ntitle: ${JSON.stringify(title)}\n${frontMatter}---\n${rewritten.join("\n").replace(/^\n+/, "\n")}`;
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

  const content = `${site}${srcDir}/content/docs`;
  const files = [
    ...Object.keys(singleDocs),
    ...guideFolders.flatMap((folder) =>
      readdirSync(`${root}docs/${folder}`)
        .filter((name) => name.endsWith(".md"))
        .map((name) => `${folder}/${name}`),
    ),
  ];
  // A page removed from docs/ must not linger in the build.
  for (const folder of guideFolders) rmSync(`${content}/${folder}`, { recursive: true, force: true });
  for (const file of files) {
    const slug = pageSlug(file);
    const out = guideFolders.includes(file.split("/")[0])
      ? `${content}/${file}`
      : `${content}/${slug}.md`;
    mkdirSync(dirname(out), { recursive: true });
    writeFileSync(out, toPage(readFileSync(`${root}docs/${file}`, "utf8"), { tag, base, file }));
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
