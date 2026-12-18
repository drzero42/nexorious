# Renovate PRs

Renovate is self-hosted (a few runs a day), not the Mend app, so `@renovatebot` comments do nothing.

## Grouping

Non-major npm and Go updates arrive **pre-grouped** — one "npm non-major" PR (`package-lock.json`) and one "go non-major" PR (`go.sum` + `goVendorHash` in `flake.nix`), configured via `packageRules` in `.github/renovate.json`. These two group PRs touch disjoint files, so they do **not** conflict with each other — merge them independently. `flake.lock` updates come from Renovate's nix manager as their own weekly lockfile-maintenance PR (Monday morning), never bundled into an unrelated PR.

The Dockerfile's images are pinned by digest, and their digest updates arrive as one "Dockerfile image digests" PR. A release ships the base image that PR pinned, so a patched Alpine reaches the container image only once it is merged.

## Release-age hold

Renovate proposes an npm, Go, PyPI, GitHub Actions or tag-pinned tool release only once it is 3 days old (`minimumReleaseAge` in `.github/renovate.json`); security updates skip the hold. A source that reports no release date must stay out of that rule: Renovate would hold its updates forever.

## Post-upgrade tasks

Renovate runs four scripts as `postUpgradeTasks` (all are in the self-hosted `allowedCommands`; the runner needs `nix` and `curl`):

- `nix/update-go-vendor-hash.sh` on every gomod update, so a Go PR (including a rebase) arrives with `goVendorHash` recomputed in the same commit. See [nix.md](nix.md).
- `ui/frontend/scripts/regen-route-tree.sh` on TanStack Router updates, so a router bump's PR arrives with the regenerated `routeTree.gen.ts`. The script also works by hand.
- `deploy/docker/legendary/update-sha256.sh` on legendary updates, so the PR arrives with `LEGENDARY_SHA256` in the `Dockerfile` matching the new wheel. The image build fails on a stale hash.
- `deploy/docker/nile/update-sha256.sh` on nile updates, so the PR arrives with `NILE_SHA256` in the `Dockerfile` and the install block in `docs/admin/storefront-sync.md` matching the new release. If the PR's image build fails at `patch`, the release no longer takes `deploy/docker/nile/library-status.patch`: check whether upstream fixed the bug, then drop or rework the patch.

No workflow pushes to Renovate branches; the `Nix Build` job in `test.yaml` only verifies.

## Same-ecosystem conflicts

A **major** PR and its same-ecosystem **group** PR both touch the same lockfile (and, for Go, `goVendorHash`), so merging one invalidates the other. Nothing in CI rebases Renovate branches — Renovate rebases a conflicted branch itself on its next run. Branches don't need to be up to date with `main` to merge (the ruleset's required checks are not strict).

To merge two same-ecosystem PRs (major + group) by hand:

1. Verify all CI checks pass on the target PR (use `gh run list --branch <branch>` — the GitHub API's `statusCheckRollup` field lags and often shows stale/empty data).
2. Merge **one PR** with `gh pr merge <n> --squash --delete-branch`.
3. The other PR now conflicts and is fixed by Renovate's rebase on its next run. Ask the user to trigger a run rather than wait for the schedule (ticking the "rebase/retry" checkbox also only takes effect on the next run).
4. Wait for the rebase to land and CI to pass (~4 min) before merging it.

## A new PostgreSQL major version

Renovate proposes the next PostgreSQL major version for the bundled databases: the Compose file's `postgres` image, and the Helm chart's StatefulSet and CloudNativePG defaults in `deploy/helm/templates/_helpers.tpl`, once that version's `-alpine` and `-standard-trixie` tags exist. Don't merge these PRs as they come. Merge them by hand, as one change, under the rule in #1326:

- Only once the container image ships that version's client tools (the `postgresql<N>-client` packages of its Alpine release; see `docs/admin/postgresql-versions.md`) and a released CloudNativePG operator supports the version.
- With the NixOS module's default server and fallback client and the Nix package's client (`postgresqlClient` in `nix/package.nix`) moved in the same PR. Renovate doesn't propose those two.
- As a `feat:` PR with the `breaking` label, set by hand, and release notes that say what an admin on each bundled database sees and does (the PR for #1668 is the model).

A Helm default applies only to a new database, and an existing database stays on its version until the admin upgrades it (#1839, and `docs/admin/upgrading-postgresql.md`).
