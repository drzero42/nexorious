// Package docs embeds the help this install serves at /help/: the user and
// admin guides (a page per Markdown file in user/ and admin/) and the Browser
// helper privacy policy, built from the Markdown files here by the site
// (site/, NEXORIOUS_SITE=help) into dist/, so an install's help always
// matches its version (ADR 0016).
//
// dist/ is gitignored and holds only a placeholder until make (or npm run
// build:help in site/) fills it, so go build works in a fresh clone; /help/
// then answers 404. A guide page links to another published page relatively
// (e.g. ../browser-helper-privacy.md), which the site rewrites to its page,
// and to any other repository file relatively too, which becomes the file on
// GitHub at the release tag (site/scripts/sync-docs.mjs).
package docs

import "embed"

// FS holds the built help site below dist/.
//
//go:embed all:dist
var FS embed.FS
