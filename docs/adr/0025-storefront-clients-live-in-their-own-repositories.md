# Storefront clients live in their own repositories

Epic Games Store sync ran `legendary`, a Python program, as a child process: Nexorious wrote the user's sign-in to a directory, ran the program, parsed what it printed and read the directory back. That needed Python in the image, a working directory on disk, a cache of legendary's files in the database (ADR 0010), and memory set aside for the child process. Amazon Games sync ran `nile` the same way.

We decided that Nexorious talks to a storefront through a Go client, and that a client for a storefront with no published API lives in its own repository, as a library that knows nothing of Nexorious. The first is [`go-epicgames`](https://github.com/drzero42/go-epicgames) (#2082), and Amazon Games has followed with [`go-amazongames`](https://github.com/drzero42/go-amazongames) (#2083). Humble Bundle has followed with [`go-humblebundle`](https://github.com/drzero42/go-humblebundle) (#2271): its client predated this decision and was moved out of `internal/services/humble` as it was, which keeps the import rules. Nothing changed for a connected user, whose stored session cookie is used as before.

`go-epicgames` says what Epic says: sign-ins, what an account owns, catalog records, offers, achievements. It carries a written description of Epic's services that a test program validates against Epic itself. Nexorious keeps its own rules in `internal/services/epicgamesstore`: which catalog categories are not games, which thing is a game and which its DLC, which offer gives a game its store ID, and what a failure means for a sync. Amazon Games is split the same way: `go-amazongames` reads the library, and `internal/services/amazongames` holds the import rules.

## The upgrade makes every Epic user connect again

The switch is a clean break in one release. A stored legendary sign-in is not converted: the first sync after the upgrade fails with the ordinary credentials failure, and the user connects Epic again. `LEGENDARY_WORK_DIR`, the Helm value `nexorious.legendaryWorkDir` and `epic_metadata_cache` are removed in the same release. A conversion would have been code that runs once per user and then stays, and it would have needed legendary's file format kept alive in a codebase that no longer runs legendary.

## The same for every Amazon user

The switch to `go-amazongames` is a clean break too, in one release. A sign-in stored through nile is not converted: the first Amazon Games sync after the upgrade fails with the ordinary credentials failure, and the user connects Amazon again. With no child process left, that release also removes Python, `tini` and nile from the image and the packages, the memory set aside for a child process, and the state of a storefront a server cannot sync.

## Considered options

- **Keep legendary, and nile.** Rejected: each sync starts a Python process, its memory has to be reserved whether or not anyone syncs that store, and a change in what it prints or stores breaks sync at an upgrade.
- **The client inside Nexorious**, as the other storefront clients are. Rejected: how to talk to a store is knowledge other programs can use, and it changes when the store changes, not when Nexorious does. In its own repository it has its own releases, and its description of the store stays free of Nexorious's rules.
- **Converting stored sign-ins at upgrade.** Rejected, as above.

## Consequences

- A fix for a change at a store is a library release, then a dependency update here.
- After a rollback to a version that ran legendary, Epic sync fails until the user connects again, and after one to a version that ran nile, Amazon Games sync does. The release notes say so.
- The server starts no other program.
