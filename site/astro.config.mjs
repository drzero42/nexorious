// @ts-check
import starlight from "@astrojs/starlight";
import { defineConfig } from "astro/config";
import starlightLinksValidator from "starlight-links-validator";

import { currentTarget, targets } from "./scripts/sync-docs.mjs";

// The public site, nexorious.org. Its pages are English only for now: the
// root locale keeps English pages unprefixed, so a translation added later
// lives under its own prefix (e.g. /da/) and no English URL changes.
//
// NEXORIOUS_SITE=help builds the help an install serves instead (ADR 0016):
// the guides and the privacy policy below /help/, with their own index page
// and no front page, /get or version number, into docs/dist/, which the
// binary embeds (docs/embed.go). It names no site URL, so it links nowhere on
// nexorious.org and has no sitemap.
const help = currentTarget() === "help";
const { base, srcDir } = targets[currentTarget()];

export default defineConfig({
  site: help ? undefined : "https://nexorious.org",
  base,
  srcDir: `./${srcDir}`,
  outDir: help ? "../docs/dist" : "./dist",
  // Every link Starlight renders ends in a slash, matching the pages
  // scripts/sync-docs.mjs links to.
  trailingSlash: "always",
  // Each guide was one page before it was split into a page per topic; its
  // old URL leads to the guide's first page. Astro adds the base path to
  // the old URL, not to the page it leads to.
  redirects: {
    "/user-guide/": `${base}user/`,
    "/admin-guide/": `${base}admin/`,
  },
  integrations: [
    starlight({
      title: "Nexorious",
      description:
        "A self-hosted catalog and tracker for the games you own across every platform and storefront.",
      logo: { src: "../ui/frontend/public/logo.svg" },
      favicon: "/favicon.svg",
      head: [
        { tag: "link", attrs: { rel: "icon", href: `${base}favicon.ico`, sizes: "32x32" } },
        { tag: "link", attrs: { rel: "apple-touch-icon", href: `${base}apple-touch-icon.png` } },
      ],
      defaultLocale: "root",
      locales: { root: { label: "English", lang: "en" } },
      social: [{ icon: "github", label: "GitHub", href: "https://github.com/drzero42/nexorious" }],
      // Outside src/, so both builds' source directories share it.
      components: { Footer: "./components/Footer.astro" },
      customCss: [
        "@fontsource/geist-sans/400.css",
        "@fontsource/geist-sans/500.css",
        "@fontsource/geist-sans/600.css",
        "@fontsource/geist-sans/700.css",
        "@fontsource/geist-mono/400.css",
        "@fontsource-variable/archivo/wdth.css",
        "./src/styles/tokens.css",
        "./src/styles/theme.css",
      ],
      sidebar: [
        ...(help ? [] : [{ label: "Get Nexorious", slug: "get" }]),
        // Each guide's pages, from its folder in docs/, in the order their
        // sidebar.order front-matter gives.
        { label: "User guide", items: [{ autogenerate: { directory: "user" } }] },
        { label: "Admin guide", items: [{ autogenerate: { directory: "admin" } }] },
        { label: "Browser helper privacy policy", slug: "privacy/browser-helper" },
      ],
      // Fails the build on a link to a page or a section that does not exist.
      plugins: [starlightLinksValidator()],
    }),
  ],
});
