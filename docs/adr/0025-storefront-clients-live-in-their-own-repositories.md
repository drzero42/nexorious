# Storefront clients live in their own repositories

Epic Games Store sync ran `legendary`, a Python program, as a child process: Nexorious wrote the user's sign-in to a directory, ran the program, parsed what it printed and read the directory back. That needed Python in the image, a working directory on disk, a cache of legendary's files in the database (ADR 0010), and memory set aside for the child process. Amazon Games sync runs `nile` the same way.

We decided that Nexorious talks to a storefront through a Go client, and that a client for a storefront with no published API lives in its own repository, as a library that knows nothing of Nexorious. The first is [`go-epicgames`](https://github.com/drzero42/go-epicgames) (#2082). Amazon Games is to follow (#2083).

The library says what Epic says: sign-ins, what an account owns, catalog records, offers, achievements. It carries a written description of Epic's services that a test program validates against Epic itself. Nexorious keeps its own rules in `internal/services/epicgamesstore`: which catalog categories are not games, which thing is a game and which its DLC, which offer gives a game its store ID, and what a failure means for a sync.

## The upgrade makes every Epic user connect again

The switch is a clean break in one release. A stored legendary sign-in is not converted: the first sync after the upgrade fails with the ordinary credentials failure, and the user connects Epic again. `LEGENDARY_WORK_DIR`, the Helm value `nexorious.legendaryWorkDir` and `epic_metadata_cache` are removed in the same release. A conversion would have been code that runs once per user and then stays, and it would have needed legendary's file format kept alive in a codebase that no longer runs legendary.

## Considered options

- **Keep legendary.** Rejected: each sync starts a Python process, its memory has to be reserved whether or not anyone syncs Epic, and a change in what it prints or stores breaks sync at an upgrade.
- **The client inside Nexorious**, as the other storefront clients are. Rejected: how to talk to Epic is knowledge other programs can use, and it changes when Epic changes, not when Nexorious does. In its own repository it has its own releases, and its description of Epic stays free of Nexorious's rules.
- **Converting stored sign-ins at upgrade.** Rejected, as above.

## Consequences

- A fix for a change at Epic is a library release, then a dependency update here.
- After a rollback to a version that ran legendary, Epic sync fails until the user connects again. The release note says so.
- Python, `tini` and the memory reserved for a child process stay until Amazon Games sync no longer runs nile (#2083).
