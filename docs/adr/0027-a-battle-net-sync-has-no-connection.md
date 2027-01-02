# A Battle.net sync has no Connection

Every other Storefront Nexorious syncs has a Connection: Nexorious stores a sign-in, reads the library itself, and does so on a schedule. Battle.net cannot be done that way without breaking Blizzard's End User License Agreement, and a stored sign-in would not hold up anyway ([research](../research/battle-net-library-sync.md), [#1687](https://github.com/drzero42/nexorious/issues/1687)).

We decided that a Battle.net Sync has no Connection. Nexorious stores no Battle.net sign-in and never connects to Battle.net. The user's own signed-in browser reads the account's games from two pages of Blizzard's account website, `account.battle.net/api/games-and-subs` and `/api/classic-games`, and hands their text to Nexorious, which runs a Sync on the games they list ([#2285](https://github.com/drzero42/nexorious/issues/2285)). The user pastes the two texts, or the Browser helper reads and hands them over in one step ([#1920](https://github.com/drzero42/nexorious/issues/1920)).

## The EULA is the reason

Section 1.C of the agreement forbids connecting to Battle.net with third-party software and collecting its data that way. With a stored sign-in, the Nexorious server would sign in to Battle.net as the user, unattended, from another machine, for as long as the Connection exists. With a handed-over library, the only thing that talks to Battle.net is the user's browser, signed in by the user, opening two pages the user can open by hand, when the user asks.

The agreement does not expressly allow the handed-over read either. It is the route that stays closest to what a person does by hand, and the same pages Playnite and GOG Galaxy's community plugin read. The guide says so, and leaves the choice to the user.

Two facts make the stored sign-in a poor trade even without the agreement. Blizzard's official API lists no owned games. A copied website session dies in under two hours when unused, so a Connection would need the server to keep visiting Battle.net to stay signed in. The one sign-in that lasts goes through Battle.net's login server, which is the connection the agreement names most plainly.

## What follows

- **A Sync without a Connection.** A Battle.net Sync starts only when a library is handed over. Battle.net has no connect or disconnect, is never scheduled and takes no sync frequency. The sync route refuses to start it.
- **It is still a Sync, not an Import.** An Import would forget every Match and Skip, so each repeat would ask the same questions again. A Sync keeps the External games and their decisions, shows what changed, and notices a game that left the account.
- **What is kept of the hand-over.** The two texts are reduced to an id and a title per game before anything is stored: the CD keys of the classic games, account names and ids are never stored or logged, and neither is the text. The reduced library waits on the user's sync config row for the Sync it started, and is removed once that Sync has read it.
- **Removals need both lists.** The Sync marks a game removed only when both lists were handed over. With one, it adds and updates. Empty lists handed over while Battle.net games are known fail the Sync, as an empty fetch does for every Storefront.
- **No client.** [ADR 0025](0025-storefront-clients-live-in-their-own-repositories.md) puts a Storefront's client in its own repository. There is none here: `internal/services/battlenet` reads handed-over text and holds the import rules, and nothing in Nexorious calls Battle.net.

## Considered options

- **A Connection from a pasted or handed-over session cookie,** kept alive by the server. Rejected: it is the unattended connection the agreement forbids, and the session dies within two hours unless the server keeps using it.
- **Signing in through Battle.net's login server,** as the desktop app does, for a sign-in that lasts. Rejected: it is the connection the agreement names most plainly, and the one project that does it keeps it switched off by default for that reason.
- **Blizzard's official OAuth API.** Rejected: it gives no list of owned games.
- **An Import of the two pages.** Rejected, as above: no remembered decisions, no removals.
- **Leaving Battle.net a manual Storefront.** Rejected: the pages are there, and typing a library in by hand is what Sync exists to avoid.

## Consequences

- A Battle.net library is as fresh as the user's last hand-over. Nothing reminds them.
- A later "make Battle.net like the other Storefronts" needs a change in the agreement, or a public API that lists owned games, not more code.
- Another Storefront with the same problem can take the same shape: a definition in `internal/storefront` with no adapter for a stored sign-in, only one for a handed-over library.
- Every game is `owned`. Battle.net's list does not tell a Game Pass game from a bought one in any response seen so far.
