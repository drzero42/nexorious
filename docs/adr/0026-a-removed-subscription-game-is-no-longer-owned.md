# A removed subscription game is no longer owned

A sync marks a game its storefront no longer lists as removed, and lists it under "Removed from storefront". The Copy the game wrote kept its Ownership status. For a game the account had through a subscription that was wrong: it said `subscription` for good, though the user could no longer play or download it ([#2272](https://github.com/drzero42/nexorious/issues/2272)). [ADR 0020](0020-a-sync-may-lower-to-no-longer-owned.md) covers a storefront that keeps listing a lapsed subscription game and says so, as the PlayStation Store does. It does nothing for a storefront that just stops listing the game, as Humble Bundle does with its Vault ([#2269](https://github.com/drzero42/nexorious/issues/2269)).

We decided that a sync that marks a game removed sets the `subscription` Copies the game wrote to `no_longer_owned`. A game that came with a subscription and is gone from the account's list is no longer the account's. The rule is general, for every storefront, as ADR 0018 and ADR 0020 are.

Only a `subscription` Copy is lowered, whether a sync or the user set it. A Copy that is `owned`, `borrowed` or `rented` stays. A storefront that stops listing a bought game has usually delisted it, and the user still has it; a `borrowed` or `rented` is the user's own arrangement, as in [ADR 0018](0018-a-sync-may-lower-owned-to-subscription.md).

A Copy is lowered only when no game the storefront still lists writes to it, by the rule ADR 0018 gave a Copy several storefront titles write: the account's other games on the storefront matched to the same game, still listed and not skipped. A title the storefront still lists as `no_longer_owned`, a lapsed one, does not keep the Copy a subscription. While another remains, the Copy keeps the ownership those games give it, so a game the account has both bought and through a subscription stays `owned` when the subscription title goes. When two titles leave in one sync, the one handled last lowers the Copy, so the order does not matter.

A game the storefront lists again needs nothing new: a sync raises `no_longer_owned` by rank, so a renewed membership brings its games back as `subscription`.

Only a sync that read the whole library marks games removed, so a failed sync lowers nothing. A sync of a storefront whose removals are not marked, as Humble Bundle's are not for now ([#1688](https://github.com/drzero42/nexorious/issues/1688)), lowers nothing either.

The sync's Diff lists the game once, under "Removed from storefront" ([ADR 0007](0007-a-game-is-counted-once.md)). It gets no status change row: the removal already says what happened, and a second row would list the game twice.

## Considered options

- **Lowering an owned Copy too.** Rejected. A storefront delists games the account bought and can still download elsewhere or already has; nothing tells that from a refund.
- **A status change row next to the removed row.** Rejected. The Diff lists each game once.
- **Leaving it to each storefront's adapter to report the game as `no_longer_owned`.** Rejected. An adapter can only report what the storefront lists; a game that is gone from the list is not there to report.

## Consequences

- The first sync after a subscription game leaves the storefront's list marks its Copy `no_longer_owned`. A game that left before this change stays `subscription`: its removal was marked by an earlier sync, and a later one does not mark it again.
- If a storefront ever leaves a subscription game out of a complete list by mistake, the sync lowers its Copy, and the next sync that lists the game raises it back to `subscription`.
- A subscription Copy the user added by hand on the same Platform and Storefront as a synced game is the same Copy, and is lowered with it.
