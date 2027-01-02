# A sync may lower owned to subscription

A sync merges each game it imports into the library and never downgrades ownership: a stored status is replaced only by one of higher rank (`owned` > `borrowed` / `rented` > `subscription` > `no_longer_owned`). That rule kept a wrong `owned` for good. The PlayStation Store sync read whether a title came with PS Plus from a field Sony no longer returns, so it imported every PS Plus title as owned ([#2099](https://github.com/drzero42/nexorious/issues/2099)). Once the field was read again, the next sync reported those titles as subscriptions, and the rank guard kept them owned.

We decided that a sync believes its storefront when it reports a subscription for a game stored as `owned`: the stored status becomes `subscription`. A storefront cannot add a subscription copy of a game the account has paid for, so a stored `owned` it reports as a subscription was imported wrongly. The rule is general, for every storefront that reports subscriptions. It was checked on a real PlayStation account; the Microsoft Store (Game Pass) is expected to behave the same but was not checked on a real account.

Several storefront titles of one game can write the same Copy: a PlayStation account can hold a bought and a PS Plus title of the same game on PS5. Each title is believed on its own, but the Copy gets the highest-ranked ownership of the titles the storefront still lists for it, so a bought title keeps the Copy owned whichever title a sync writes last. Without that, the result would depend on the order of the writes, and every sync would list the game as changed twice.

It was the only lowering until [ADR 0020](0020-a-sync-may-lower-to-no-longer-owned.md) let a sync lower `owned` and `subscription` to `no_longer_owned`, and [ADR 0026](0026-a-removed-subscription-game-is-no-longer-owned.md) a `subscription` whose game the storefront stops listing. A stored `borrowed` or `rented` stays, since a sync cannot know the user's own arrangement better than the user. Raising by rank is unchanged, so a `no_longer_owned` the user set by hand is raised when the storefront reports the game, as owned or as a subscription: a storefront that lists a game as the account's says the account has it again, as when a PS Plus subscription is renewed. Only a sync lowers: an import or a game added by hand keeps the stored `owned`, because neither speaks for the storefront.

The change is recorded in the sync's Diff as a status change from owned to subscription, the same row an upgrade gets.

## Considered options

- **A one-off fix-up of existing rows.** A migration, or a command, setting PS Plus titles to `subscription`. Rejected. Nothing in the database tells a wrongly imported PS Plus title from a bought one; only the next sync's report does, and the general rule makes that sync correct them.
- **Lowering only for the PlayStation Store.** Rejected. The argument (a storefront cannot add a subscription copy of a paid-for game) holds for any storefront that reports subscriptions, and a per-storefront exception would be one more rule to find.
- **Keeping `no_longer_owned` when a sync reports a subscription.** Rejected. A renewed subscription would then leave its games `no_longer_owned` for good, though the storefront lists them as the account's again.

## Consequences

- The next sync of an affected account lowers every wrongly owned PS Plus title, and its Diff lists each one as a status change.
- A storefront must not report a game the account no longer has through a lapsed subscription as a subscription: the rank would raise a `no_longer_owned` back to `subscription` at every sync. It reports such a game as `no_longer_owned`, which a sync may lower to ([ADR 0020](0020-a-sync-may-lower-to-no-longer-owned.md)).
- A Copy is lowered only when no title the storefront lists for it is owned. A title the storefront stops listing no longer counts, so its Copy can then be lowered by the titles that remain.
- If a storefront ever reports a bought game as a subscription, the sync lowers it to `subscription`, and the user has to set it back by hand after each sync until the storefront is fixed.
