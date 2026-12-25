# Nintendo eShop DLC import

The Nintendo eShop sync does not import the DLC a Nintendo Account owns.

## Why this is out of scope

Nintendo does not say which DLC an account owns to the sign-in Nexorious
stores. A virtual game card only has a flag for "holds add-on content", and
Nintendo's own account portal shows no more than "Downloadable content". The
query that looks like the list of owned titles is refused with 403. The tests
are in
[the research note](../docs/research/nintendo-eshop-library-sync.md#owned-add-ons-not-readable-2026-12-25).

The flag is not enough to import from. A game can have several DLCs, and the
add-on content may be an item pack IGDB does not list, so a guess would add
DLC the user never bought.

Getting past the refusal would mean using another Nintendo app's API key, with
an account that holds the user's purchases. Nexorious does not do that.

Users add the DLC by hand with **Add DLC** on the game's page.

This is worth reopening if Nintendo starts naming the add-ons on a card, or
allows the list of owned titles.

## Prior requests

- #2080: "Import owned Nintendo eShop add-on content in the Nintendo eShop sync"
