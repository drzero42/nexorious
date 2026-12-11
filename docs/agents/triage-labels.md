# Triage Labels

The skills speak in terms of five canonical triage roles. This file maps those roles to the actual label strings used in this repo's issue tracker.

| Label in mattpocock/skills | Label in our tracker | Meaning                                  |
| -------------------------- | -------------------- | ---------------------------------------- |
| `needs-triage`             | `needs-triage`       | Maintainer needs to evaluate this issue  |
| `needs-info`               | `needs-info`         | Waiting on reporter for more information |
| `ready-for-agent`          | `ready-for-agent`    | Triaged and ready to be worked on        |
| `ready-for-human`          | `ready-for-human`    | Requires human implementation            |
| `wontfix`                  | `wontfix`            | Will not be actioned                     |

When a skill mentions a role (e.g. "apply the AFK-ready triage label"), use the corresponding label string from this table.

Edit the "Label in our tracker" column to match whatever vocabulary you actually use.

## Area label

`frontend` marks an issue whose main work is in `ui/`: the React SPA or the standalone pages (`migrate/`, `db-error/`, `setup/`). Apply it when triaging. An issue without it is backend, CLI, deploy or docs work. An issue that only adds a code to the SPA's error catalog alongside a server change does not get it.

## Help wanted

`help wanted` marks an issue the maintainer won't work on themselves, usually because it needs hardware, an account or a storefront library they don't have. It says who does the work, not whether the issue is ready, so it can sit alongside `needs-info` or `ready-for-human`. Applying it replaces `deferred`. When applying it, comment on the issue with what is missing, so a contributor knows whether they can help.
