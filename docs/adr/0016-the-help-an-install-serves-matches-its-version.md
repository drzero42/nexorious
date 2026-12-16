# The help an install serves matches its version

The user and admin guides describe one version of Nexorious. A setting, a page or a command they explain may not exist yet in an older install, or may have changed since. Nexorious ships several releases a week, and many installs stay on an older one for a while. An admin also needs the guides most when the app cannot show its normal pages: on the migration page after an upgrade, on the setup page of a fresh install, or on the database-error page.

We decided that the help an install serves always matches its version. The binary embeds the guides and the Browser helper privacy policy, built as a static site by the same Starlight site as nexorious.org, with the base path `/help/`. The server serves it at `/help/` without a session, in every app state. The SPA and the standalone pages link to sections in it. The public site follows the same rule: it is built from the latest release tag, never from `main`, so nexorious.org shows the help of the newest release.

## Considered options

- **Version-pinned links to nexorious.org, plus a version picker.** The site keeps a copy of the guides for each release, and an install links to its own. Rejected for now. Starlight has no versioning, so we would have to build and host every version ourselves. With several releases a week, search engines would list near-identical copies of every page. And the embedded help already covers old installs, without needing the site to be reachable.
- **Latest only.** An install links to the current guides on nexorious.org. Rejected. An older install would get help for features it does not have. The help would also be missing offline, behind a firewall that blocks outside sites, and on the pages that show when the server is not ready.

## Consequences

- The help build is part of every build that produces a binary: `make`, the Dockerfile, the Nix package and the release artifacts. `docs/dist/` is gitignored and holds a placeholder, so `go build` works in a fresh clone, and `/help/` answers 404 until the help is built.
- Each link from the app into the help names a page and section in one list in the SPA, or in a standalone page. The site CI job fails when one of them no longer exists in the built help.
- The help pages run Starlight's inline scripts, so `/help/` has its own Content-Security-Policy. It allows those scripts by hash, computed from the embedded pages when the server starts.
- There is no version picker before 1.0. We can add one later if old versions need to stay readable on the public site.
