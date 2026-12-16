// Package docs embeds the in-app Markdown guides so the running binary can
// serve them at /api/docs/:slug. Only the user and admin guides are embedded;
// the other docs here (reference docs, the Browser helper's privacy policy)
// live in the repo for GitHub viewing but are intentionally not embedded or
// served in-app.
package docs

import "embed"

// FS holds the two in-app guides. The SPA (ui/frontend/src/lib/doc-links.ts)
// turns a relative link to any docs/*.md file into the in-app route
// /help/<slug>, which 404s for a file not embedded here; only a relative link
// outside docs/ becomes a GitHub source URL. So a guide links to the other
// guide relatively, and to any other doc by its absolute GitHub URL.
//
//go:embed user-guide.md admin-guide.md
var FS embed.FS
