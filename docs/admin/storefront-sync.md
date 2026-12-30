---
sidebar:
  order: 11
---

# Storefront sync

Storefront syncs need nothing from you as the operator: nothing to install and nothing to set. Each user supplies their own sign-in from the sync pages, and Nexorious talks to the store's own services directly, so the server only needs outbound HTTPS.

For Amazon Games, itch.io, the Microsoft Store and the Nintendo eShop, a sign-in in progress is carried by the user's browser, encrypted with `DB_ENCRYPTION_KEY`, so it finishes on any replica and survives a restart. Changing that key during a sign-in means starting it again.

## Why sync and import take a while

Syncs and imports are paced deliberately, so a first run over a large library isn't instant. Every game brought in is looked up in IGDB for its metadata, and both IGDB and the storefront APIs cap how many requests they accept per second. Nexorious throttles its outbound calls to stay within those published limits — exceeding them risks HTTP 429s and temporary blocks that would only slow things down further. This is expected behaviour, not a misconfiguration, and it's the answer when a user asks why a large sync is taking a while.

The defaults already match the providers' limits, so there's normally nothing to change. The rates and burst allowances are tunable if you have a reason — see `IGDB_REQUESTS_PER_SECOND`, `IGDB_BURST_CAPACITY`, `STEAM_REQUESTS_PER_SECOND`, and `STEAM_BURST_CAPACITY` in the [configuration reference](configuration.md#full-reference). Lower them only if asked to; raising them past what a provider allows is counterproductive.
