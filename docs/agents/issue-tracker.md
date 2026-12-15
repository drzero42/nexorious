# Issue tracker: GitHub

Issues and specs for this repo live as GitHub issues. Use the `gh` CLI for all operations.

## Conventions

- **Create an issue**: `gh issue create --type <Type> --title "..." --body "..."` (see [Issue types and labels](#issue-types-and-labels)). Use a heredoc for multi-line bodies.
- **Read an issue**: `gh issue view <number> --json number,title,body,labels,comments`.
- **List issues**: `gh issue list --state open --json number,title,body,labels,comments --jq '[.[] | {number, title, body, labels: [.labels[].name], comments: [.comments[].body]}]'` with appropriate `--label` and `--state` filters.
- **Make an issue a sub-issue of a parent**: `gh issue create --parent <parent> ...`, or `gh issue edit <parent> --add-sub-issue <child>` afterwards (`gh` 2.94+). Older `gh`: `gh api --method POST repos/<owner>/<repo>/issues/<parent>/sub_issues -F sub_issue_id=<child-db-id>` (database id, as in **Blocking** below). Without sub-issues, put `Part of #<parent>` at the top of the child body.
- **Comment on an issue**: `gh issue comment <number> --body "..."`
- **Apply / remove labels**: `gh issue edit <number> --add-label "..."` / `--remove-label "..."`
- **Set the type**: `gh issue edit <number> --type <Type>`; find issues by type with `gh issue list --search "type:Bug"`, and untyped ones with `--search "no:type"`.
- **Close**: `gh issue close <number> --comment "..."`
- **Check whether an issue is taken**: `gh issue view <number> --json assignees,closedByPullRequestsReferences`. An assignee or an open PR that closes it means someone holds it ([CONTRIBUTING.md](../../CONTRIBUTING.md#claiming-an-issue)).
- **Claim an issue**: comment `/assign` (`gh issue comment <number> --body /assign`); the claim bot assigns you and confirms. Release with `/unassign`. A claim with no open PR that closes the issue expires after 14 days.

Infer the repo from `git remote -v`; `gh` does this automatically when run inside a clone.

## Issue types and labels

Every issue gets exactly one issue type. Types are defined on the drzero42 account, not the repo.

| Type    | Use when                                                                                                                                        |
| ------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| Bug     | Existing behaviour is wrong: a wrong result, a crash, data loss, a security hole, a failing or flaky test.                                      |
| Feature | It changes what a user, admin or client (SPA, nexctl, MCP, REST, Browser helper) can do or see, including an undecided idea or request.         |
| Task    | It changes nothing a user can do or see: refactoring, tech debt, docs, CI, release chores, scaffolding, switching a disabled behaviour back on. |
| Epic    | It tracks sub-issues and no single PR closes it. The claim bot exempts it from claiming.                                                        |

Labels never repeat the type: an issue does not get `bug` or `enhancement`. Those two labels are for PRs, where `pr-labels.yaml` sets them from the commit type for the release notes (PRs have no type). On an issue, labels carry what the type doesn't: triage state ([triage-labels.md](triage-labels.md)), area (`frontend`, `browser-helper`), theme (`security`, `performance`, `observability`, `tech-debt`, `documentation`), and `help wanted` / `deferred`. A request for new docs is Task + `documentation`; a security fix is Bug + `security`.

## Pull requests as a triage surface

**PRs as a request surface: no.** _(Set to `yes` if this repo treats external PRs as feature requests; `/triage` reads this flag.)_

When set to `yes`, PRs run through the same labels and states as issues, using the `gh pr` equivalents:

- **Read a PR**: `gh pr view <number> --comments` and `gh pr diff <number>` for the diff.
- **List external PRs for triage**: `gh api --paginate 'repos/{owner}/{repo}/pulls?state=open' --jq '.[] | select(.author_association | IN("OWNER","MEMBER","COLLABORATOR") | not) | {number, title, author: .user.login, author_association, labels: [.labels[].name]}'`.
- **Comment / label / close**: `gh pr comment`, `gh pr edit --add-label`/`--remove-label`, `gh pr close`.

GitHub shares one number space across issues and PRs, so a bare `#42` may be either: resolve with `gh pr view 42` and fall back to `gh issue view 42`.

## When a skill says "publish to the issue tracker"

Create a GitHub issue.

## When a skill says "fetch the relevant ticket"

Read it as in **Read an issue** above.

## Wayfinding operations

Used by `/wayfinder`. The **map** is a single issue with **child** issues as tickets.

- **Map**: a single issue labelled `wayfinder:map`, holding the Notes / Decisions-so-far / Fog body. `gh issue create --label wayfinder:map`.
- **Child ticket**: an issue linked to the map as a GitHub sub-issue (see **Make an issue a sub-issue of a parent**). Where sub-issues aren't enabled, add the child to a task list in the map body and put `Part of #<map>` at the top of the child body. Labels: `wayfinder:<type>` (`research`/`prototype`/`grilling`/`task`). Once claimed, the ticket is assigned to the driving dev.
- **Blocking**: GitHub's **native issue dependencies**, the canonical, UI-visible representation. Add an edge with `gh api --method POST repos/<owner>/<repo>/issues/<child>/dependencies/blocked_by -F issue_id=<blocker-db-id>`, where `<blocker-db-id>` is the blocker's numeric **database id** (`gh api repos/<owner>/<repo>/issues/<n> --jq .id`, _not_ the `#number` or `node_id`). GitHub reports `issue_dependencies_summary.blocked_by` (open blockers only, the live gate). Where dependencies aren't available, fall back to a `Blocked by: #<n>, #<n>` line at the top of the child body. A ticket is unblocked when every blocker is closed.
- **Frontier query**: list the map's open children (`gh issue list --state open`, scoped to the map's sub-issues / task list), drop any with an open blocker (`issue_dependencies_summary.blocked_by > 0`, or an open issue in the `Blocked by` line) or an assignee; first in map order wins.
- **Claim**: as in **Claim an issue** above, the session's first write.
- **Resolve**: `gh issue comment <n> --body "<answer>"`, then `gh issue close <n>`, then append a context pointer (gist + link) to the map's Decisions-so-far.
