# Contributing to Nexorious

Thanks for helping out. This page covers how to pick up work without colliding with someone else, and what a pull request needs. To build and run Nexorious, see the [Development Guide](DEV.md): development happens inside `devenv shell`, which provides the toolchain and installs the git hooks, including the pre-push hook that runs the full test suites. If you work with an AI coding agent, see [Working with an AI agent](#working-with-an-ai-agent).

To report a security problem, follow [SECURITY.md](SECURITY.md) instead of opening an issue.

## Claiming an issue

Several people work on Nexorious, so before you start on an issue, make sure nobody else is already working on it.

An issue is **taken** when it has an **assignee**, or an **open pull request linked to it**: one with `Closes #<issue>` or `Part of #<issue>` in its description (draft PRs count). Any other open issue is free for anyone, the maintainer included. An issue labelled `ready-for-agent` or `ready-for-human` has been triaged and is ready to be worked on.

An issue labelled `help wanted` is one the maintainer won't pick up, usually because it needs hardware, an account or a storefront library they don't have to build and test it. It is free for you to claim, and the maintainer will still review your work and answer questions. The issue says what it is waiting for.

Pick an issue labelled `ready-for-agent`, `ready-for-human` or `help wanted`, not one that is `needs-triage`, `needs-info` or unlabelled: an untriaged issue may still change, and your work with it. Claim it before you start on it by commenting `/assign` on the issue. A bot assigns it to you and confirms. Maintainers claim the same way, so every claim shows in the issue's thread; anyone with write access can also claim or release an issue for someone else with `/assign @user` or `/unassign @user`; GitHub only assigns a user who has commented on the issue or has write access. Then:

- **Open a PR when your work is ready**, with `Closes #<issue>` in its description. That links it to the issue and keeps your claim for as long as the PR is open.
- **Use `Part of #<issue>`** for a PR that moves an issue forward without finishing it. It holds the issue the way `Closes` does, but doesn't close it on merge.
- **A claim without an open PR expires.** After 7 days the bot reminds you, and after 14 days it releases the issue. Comment `/assign` again to keep it for another 14 days.
- **Comment `/unassign`** if you stop working on it, so someone else can pick it up.

If an issue you want is taken, ask in the issue: the person holding it may welcome help or be ready to hand it over. A PR linked to an issue claimed by someone else gets a warning comment from the bot, and one linked to an issue that isn't ready, or that you haven't claimed, gets a note (unless you have write access, or the issue's type is Epic).

## Pull requests

- Work on a branch and open a PR against `main`. Every change lands through a PR and is squash-merged.
- **Title the PR as a [Conventional Commit](https://www.conventionalcommits.org/)** (`fix: …`, `feat: …`, `docs: …`, `chore: …`). The title becomes the commit message on `main`, and release-please builds the release from it. Until 1.0, don't mark a change as breaking with `!` or a `BREAKING CHANGE:` line; see [Version bump rules](DEV.md#version-bump-rules-pre-10).
- **Put `Closes #<issue>` in the description** for each issue the PR resolves, so it links to the issue and closes it on merge.
- Include a test when you change non-trivial logic, and keep the CI checks green.

## Working with an AI agent

Start your agent from inside `devenv shell`. The checks it runs after each edit need the dev toolchain, and without it they quietly do nothing. Your agent reads [AGENTS.md](AGENTS.md), which holds the project's rules, these included.

The repo is set up for [Matt Pocock's engineering skills](https://github.com/mattpocock/skills), which the maintainer uses: the files in `docs/agents/` tell them how this project tracks issues, labels them and names things. `tdd`, `diagnosing-bugs` and `pr` are the ones most useful for contributors. Installing them is optional, and the rules in this file and `AGENTS.md` apply either way.
