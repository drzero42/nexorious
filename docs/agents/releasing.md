# Releasing

Releases are produced by [release-please](https://github.com/googleapis/release-please) from the Conventional Commits on `main`.

`main` has two release-please packages, each with its own release PR: Nexorious (the repository root, tags `vX.Y.Z`) and the Browser helper (`extension/`, tags `browser-helper-vX.Y.Z`). Nexorious's package excludes `extension/`, so a PR that changes only `extension/` bumps only the helper, and the `PR Labels` workflow gives it the `browser-helper` label, which keeps it out of Nexorious's release notes. A helper release is never marked the repository's latest release (`make-latest: false`): Nexorious's update check reads GitHub's latest release. The rest of this page is about Nexorious; the helper's release and its checklist are in [`extension/README.md`](../../extension/README.md#release), and a helper release gets a summary too, through this page's [Cutting a release](#cutting-a-release) steps.

## How a PR becomes a commit

PRs are squash-merged with `squash_merge_commit_title=PR_TITLE` and `squash_merge_commit_message=BLANK`, so every commit on `main` is exactly `<PR title> (#N)` with no body, and the **PR title** is what release-please parses. The PR description never reaches the commit (#1208: Renovate's release-notes descriptions broke release-please's parser and silently dropped commits from the changelog); follow `(#N)` to the PR for context. The only way to give release-please more than the title is an override block in the PR description (see [Overrides](#overrides)). The `PR Commit Message` workflow parses whichever message release-please will use, and fails a PR whose title has no Conventional Commit type (unless an override block replaces it) or that has a `Release-As:` / `BREAKING CHANGE:` line outside an override block.

| Prefix | Effect |
|---|---|
| `feat: …` | minor bump |
| `fix: …` | patch bump |
| `feat!: …` (or a `BREAKING CHANGE:` footer inside an override block) | **major bump** |
| `chore:`, `ci:`, `docs:`, `refactor:`, `test:` | no release |

## Release notes

release-please writes the GitHub Release and `CHANGELOG.md` from GitHub's generated release notes (`"changelog-type": "github"`), so each entry is the merged **PR title** with its author, plus a "New Contributors" section. The version bump still comes from the Conventional Commit, but an override block's wording does not reach the notes: to reword an entry, edit the merged PR's title before the release.

Categories are label-driven (`.github/release.yml`), and the `PR Labels` workflow (`pr-labels.yaml`, `pull_request_target` so fork PRs get labelled too) sets them from the commit type: `breaking` (`!` or a `BREAKING CHANGE:` footer), `enhancement` (`feat`), `bug` (`fix`/`perf`/`revert`), `dependencies` (`feat`/`fix` with scope `deps`), and `internal` for everything else, which the notes exclude. Labels are read when the notes are generated, so a wrong label can be fixed on the merged PR any time before the release. The workflow only ever adds `breaking`, never removes it: a pre-1.0 breaking change can't use `feat!:` (that cuts 1.0.0), so give its PR the `breaking` label by hand, and the release's summary explains the change (see [Cutting a release](#cutting-a-release)).

Each release also starts with a short **summary** written by hand when it is cut. At merge, release-please copies the GitHub Release text from the release PR's description (the version's section inside `<details>`), not from `CHANGELOG.md`, and it does not regenerate it; `CHANGELOG.md` is a file on the release PR's branch. So the summary goes into both, by hand. release-please rebuilds the release PR, description and branch, on every push to `main`, which drops those edits: they are the last thing done before the merge. The in-app changelog (`internal/changelog`) reads only `### ` headings and `* ` items under a version, so the summary is a `### Summary` heading with `*` bullets.

## Cutting a release

1. Wait until there is a `feat:` or `fix:` on `main` since the last release (otherwise release-please's Release PR will be empty).
2. Find the open release PR, titled `chore(main): release X.Y.Z`, on the branch `release-please--branches--main` (opened by `release-please-action`).
3. Review the proposed `CHANGELOG.md` diff (fix a misfiled entry by correcting the merged PR's label or title, then let release-please re-run), and the `Chart.yaml` / `docker-compose.yml` version bumps.
4. Read every PR merged since the last release (listed in the release PR): its title and description, and the issues it closes, with their comments. The issues often carry what changes for an admin and why. While reading, check that every breaking change carries the `breaking` label: before 1.0 it is set by hand and can be forgotten. A change to the Helm chart's values that existing installs must make (a value to add, rename or move) is a breaking change: give it the `breaking` label, and the summary gives the values to add.
5. Draft the summary for someone running Nexorious from what you read. Each thing worth knowing gets a bullet of a line or two: new features worth trying, behaviour that changed, anything the admin has to do when upgrading. Refactoring, internal work and small fixes nobody will notice share one closing bullet with no details. Write it as a `### Summary` heading with `*` bullets.

   The summary always says when the release changes which PostgreSQL versions work, because admins get no other warning (#1326): when it raises the minimum version Nexorious runs on; when it changes the versions the container image can back up and restore (its `pg_dump`/`psql` come from the image's Alpine release, so check every bump of the Alpine base); and when it moves the version a bundled database (Compose, the Helm StatefulSet or CloudNativePG, the NixOS module) starts with. Link the admin guide's "Upgrading PostgreSQL to a new major version".
6. Show the draft to the user and wait for their approval before adding it anywhere.
7. As the last thing before merging, add the approved summary to the release PR, directly under the `## X.Y.Z (date)` heading, in both places: `CHANGELOG.md`, committed to `release-please--branches--main`, and the PR description, inside that version's `<details>` section.
8. Merge the Release PR once the checks on that commit are green. If anything is merged to `main` first, release-please rewrites the PR: add the summary again. On merge release-please creates the `vX.Y.Z` tag and publishes a GitHub Release; `release-artifacts.yaml` then builds — for amd64 and arm64, from one per-arch binary — the raw binary, `.deb`, `.rpm`, and a multi-arch container image, smoke-tests the packages and checks the amd64 image runs as it should, uploads the release assets, pushes the image (semver tag + `latest`) and Helm chart, and advances the `release` branch.
9. Check that the GitHub Release starts with the summary.

The **`nexctl`** client ships the same way minus server-only pieces: per-arch raw binary + `.deb`/`.rpm` (via `deploy/packaging/nfpm-nexctl.yaml`, smoke-tested in each `smoke-test` job, before the server package, by `deploy/packaging/smoke-test-nexctl.sh`), but **no container image or Helm chart**. Both binaries share one repo version. There is no nightly/dev build flow; non-release artifacts do not exist.

## Overrides

To force the next release to a specific version, put an override block in the **PR description** before squash-merging, holding the full commit message — title line, blank line, `Release-As: X.Y.Z`:

```
BEGIN_COMMIT_OVERRIDE
fix: <the PR title>

Release-As: X.Y.Z
END_COMMIT_OVERRIDE
```

A bare `Release-As:` line in the description does nothing (squash commits have no body) and fails the `PR Commit Message` check. An empty override block is ignored by release-please. release-please splits on the bare start token, so a PR description carries it only when an override is meant — even a mention in prose or backticks turns the rest of the description into the commit message (the `PR Commit Message` check catches this). `main` is protected, so an override always travels through a PR.

To skip a release after an unwanted `feat:` / `fix:` lands: close the Release PR; release-please reopens it on the next push to main, so a true skip requires absorbing the change into the next legitimate release.

## Promoting to 1.0.0

A `feat!:` commit (or `BREAKING CHANGE:` footer) produces a `1.0.0` Release PR when the current version is `0.x.y`. Merge that PR to cut 1.0.0.
