/**
 * Every place the app links into the guides this server serves at /help/: a
 * static site embedded in the binary (docs/embed.go), built for this version.
 * /help/ is not an SPA route, so these are full-page links (a plain `<a>`,
 * never the router's `Link`), opened in a new tab so the app stays where it
 * was. Add a link here, never inline: the site CI job checks that each page
 * and section exists in the built guides (site/test-help/), so a renamed
 * heading fails there instead of leaving a dead link.
 */
export const helpLinks = {
  userGuide: '/help/user/',
  adminGuide: '/help/admin/',
  browserHelper: '/help/user/browser-helper/',
  helpAndFeedback: '/help/user/help-and-feedback/',
  databaseRoleWarning: '/help/admin/database-role/#fixing-the-database-role-warning',
  postgresqlVersions: '/help/admin/postgresql-versions/',
} as const;

/** The attributes of a link into the guides: it opens in a new tab. */
export const helpLinkProps = { target: '_blank', rel: 'noopener' } as const;
