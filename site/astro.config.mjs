// @ts-check
import starlight from "@astrojs/starlight";
import { defineConfig } from "astro/config";
import starlightLinksValidator from "starlight-links-validator";

// The public site, nexorious.org. Its pages are English only for now: the
// root locale keeps English pages unprefixed, so a translation added later
// lives under its own prefix (e.g. /da/) and no English URL changes.
export default defineConfig({
  site: "https://nexorious.org",
  // Every link Starlight renders ends in a slash, matching the pages
  // scripts/sync-docs.mjs links to.
  trailingSlash: "always",
  integrations: [
    starlight({
      title: "Nexorious",
      description:
        "A self-hosted catalog and tracker for the games you own across every platform and storefront.",
      logo: { src: "../ui/frontend/public/logo.svg" },
      favicon: "/favicon.svg",
      head: [
        { tag: "link", attrs: { rel: "icon", href: "/favicon.ico", sizes: "32x32" } },
        { tag: "link", attrs: { rel: "apple-touch-icon", href: "/apple-touch-icon.png" } },
      ],
      defaultLocale: "root",
      locales: { root: { label: "English", lang: "en" } },
      social: [{ icon: "github", label: "GitHub", href: "https://github.com/drzero42/nexorious" }],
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
        { label: "Get Nexorious", slug: "get" },
        { label: "User guide", slug: "user-guide" },
        { label: "Admin guide", slug: "admin-guide" },
        { label: "Browser helper privacy policy", slug: "privacy/browser-helper" },
      ],
      // Fails the build on a link to a page or a section that does not exist.
      plugins: [starlightLinksValidator()],
    }),
  ],
});
