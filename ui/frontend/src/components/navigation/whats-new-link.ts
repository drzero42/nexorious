// The link that opens the in-app changelog: the dashboard with changelog=1, as
// the server's push notification about a new version links to
// (changelogPath in internal/notify/link.go).

/** The dashboard search that links to the changelog. */
export interface ChangelogSearch {
  changelog?: number;
}

/** Reads the changelog parameter from a route's raw search. */
export function parseChangelogSearch(search: Record<string, unknown>): ChangelogSearch {
  return search.changelog === undefined ? {} : { changelog: Number(search.changelog) };
}

/** Reports whether a search links to the changelog. */
export function isChangelogLink(search: { changelog?: unknown }): boolean {
  return String(search.changelog) === '1';
}
