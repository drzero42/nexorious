# A sync may lower to no_longer_owned

A sync merges each game it imports into the library and replaces a stored ownership only with one of higher rank (`owned` > `borrowed` / `rented` > `subscription` > `no_longer_owned`). [ADR 0018](0018-a-sync-may-lower-owned-to-subscription.md) made one exception: a sync lowers `owned` to `subscription`. No sync ever set `no_longer_owned`, so a PS Plus title the account lost when its membership lapsed, or when it left the catalogue, stayed `subscription` for good ([#2103](https://github.com/drzero42/nexorious/issues/2103)). The PlayStation Store still lists such a title among the account's purchases, with `isActive: false`.

We decided that a sync believes its storefront when it reports a game as `no_longer_owned` over a stored `owned` or `subscription`: the stored status becomes `no_longer_owned`. The PlayStation Store adapter reports a PS Plus title with `isActive: false` that way. A bought title stays `owned` whatever its `isActive`: the only inactive bought titles seen are pre-orders, which are not lapsed. A title without the field counts as active, so a response that drops it does not mark the whole PS Plus catalogue lapsed.

Lowering from `owned` is needed as well as from `subscription`. A release can ship this together with ADR 0018's correction, and an install that ran no sync in between still stores its lapsed PS Plus titles as `owned`. ADR 0018's argument holds for them: a title that came with a subscription was never bought.

The rest of ADR 0018 applies unchanged:

- A stored `borrowed` or `rented` is never lowered.
- Only a sync lowers: an import or a game added by hand never does.
- A Copy gets the highest-ranked ownership of the titles the storefront still lists for it. A game with a bought and a lapsed PS Plus title on PS5 stays `owned`; a game whose only title on a platform is a lapsed PS Plus title becomes `no_longer_owned` there.
- A renewed membership needs nothing new: a title the storefront reports as a subscription again is raised from `no_longer_owned` by rank.

The change is recorded in the sync's Diff as a status change, the same row ADR 0018's lowering gets.

A storefront that stops listing a subscription game, where this one keeps listing it, is covered by [ADR 0026](0026-a-removed-subscription-game-is-no-longer-owned.md).

## Considered options

- **Lowering only from `subscription`.** Rejected. An install that never synced between ADR 0018's correction and this change would keep its lapsed PS Plus titles `owned`, and no later sync would correct them.
- **Treating a missing `isActive` as inactive.** Rejected. Sony has dropped a field this sync relied on before ([#2099](https://github.com/drzero42/nexorious/issues/2099)); reading a missing field as lapsed would mark every PS Plus title the account has as no longer owned.
- **Lowering only for the PlayStation Store.** Rejected, as in ADR 0018: the argument holds for any storefront that reports a lapsed subscription, and a per-storefront exception would be one more rule to find.

## Consequences

- The first sync after this change marks every lapsed PS Plus title `no_longer_owned`, and its Diff lists each one as a status change.
- A first sync adds a lapsed PS Plus title the library doesn't have, as `no_longer_owned`: the library is the same whether it was synced before or after the membership lapsed.
- A storefront must report a game it lists only through a lapsed subscription as `no_longer_owned`, never as a subscription; the PlayStation Store is the only one that does so today.
- If a storefront ever reports a game the account has as `no_longer_owned`, the sync lowers it, and the user has to set it back by hand after each sync until the storefront is fixed.
- When the PlayStation Store reports a title as active again after a renewed membership, the next sync raises it back to `subscription` by rank.
