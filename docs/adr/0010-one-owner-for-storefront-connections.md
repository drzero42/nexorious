# internal/storefront owns storefront Connections

A user's Connection to a storefront is the sign-in stored, encrypted, in `user_sync_configs.storefront_credentials`. Its JSON is the interface between "connect" and "sync", and it had no shared type. The connect handlers in `internal/api/sync.go` wrote it as map literals, and three other places read it back through their own anonymous structs: the sync adapter factory in `cmd/nexorious/serve.go`, the store-link resolver factory, and the GET connection handlers. The persistence (store, clear, take, load) sat in the HTTP handler, and saving a sign-in a sync refreshed sat in `cmd/nexorious`. The layout had a concrete risk: the GOG refresh re-marshalled the stored JSON from a struct that knew two fields, so a field connect started storing would be dropped by the first token refresh.

We decided that `internal/storefront` owns the Connection (#1411, #1483):

- **The stored shape**, defined once per storefront. Steam, PlayStation Store, GOG and Humble Bundle have exported typed credentials that the connect handlers store and every reader decodes. Epic's legendary snapshot and Amazon's nile user data stay opaque: their service packages own those shapes, and the module stores and loads them unchanged (both since typed, see the last two updates).
- **Persistence**: `Connections` stores (clearing `credentials_error`), clears, takes and loads a Connection.
- **Building the library adapter** from a stored Connection, through a registry with one definition per storefront. The shared load path (no sign-in, a failed decrypt, an undecodable value: `ErrCredentials`) is written once.
- **Saving a refreshed sign-in**, only while the stored ciphertext is still the one the sync last read or wrote, in one `UPDATE`, and binding a credentials failure to that ciphertext (`storefrontadapter.CredentialsErrorFor`).

The module imports the storefront service packages, `storefrontadapter`, `internal/crypto` and `internal/db/models`, and neither `internal/api`, `internal/worker/tasks` nor `internal/joblifecycle`. The sync worker keeps taking its adapter factory as an injected function; `serve.go` passes the module's.

## Considered options

- **Typed credentials in the service packages.** Rejected: the stored shape is the module's concern, not the storefront API's. The service adapters take plain strings and stay unaware of how the sign-in is stored.
- **Typing Epic and Amazon too.** Rejected: their stored value is whatever legendary and nile produce, and a typed copy would drop fields those tools add. (Both are typed since Nexorious runs neither tool, see the last two updates.)

## Consequences

- **Moved in stages.** This first slice moves the stored shape, persistence and adapter building. The connect, status and disconnect handlers stay in `internal/api` and only call the module (#1485). The store-link resolver factory stays in `serve.go` but decodes PlayStation credentials through the module's type (#1487; since moved, see the second update). The Amazon disconnect still decrypts the sign-in `Take` returns, in its background device sign-out, until the disconnect handlers move in (since moved; see the update below). No guard test checks the ownership yet; #1487 adds one (since added, see the second update).
- **Outside by design (since moved in, see the third update):** `credentials_error` was storefront health, left to a later change. `Store` still cleared it, as connecting did before, and the worker's `flagCredentialsError` still compared `storefront_credentials` in its `UPDATE`.
- **Compatible with stored data:** the JSON field names are unchanged and decoding ignores unknown fields (older PlayStation rows carry four nobody reads), so existing Connections keep working without reconnecting.

## Update: connecting moved in (#1485)

The connect, status and disconnect flows are now the module's too. Each storefront has its own connect operation (`ConnectSteam`, `ConnectPlayStationStore`, `ConnectGOG`, `ConnectHumbleBundle`, `ConnectEpicGamesStore`, and Amazon's two-step `StartAmazonGamesSignIn` and `ConnectAmazonGames`); there is no common one. Each operation validates its input and returns typed errors, and the handlers in `internal/api` map those to the unchanged HTTP responses. Epic's legendary cleanup and Amazon's background device sign-out are part of their storefront's disconnect (`DisconnectEpicGamesStore`, `DisconnectAmazonGames`). Amazon's sealed sign-in attempt moved unchanged. With that, the module is the only place a stored sign-in is decrypted, apart from the store-link resolver (#1487), and the handler no longer holds the encrypter.

## Update: store links moved in, and the guard (#1487)

Store links are now an optional part of a storefront's definition: how to build a product-page URL from one (`StoreURL`) and how to build its resolver (`Connections.StoreLinkResolverFactory`). Steam, PlayStation Store, Epic and GOG have both; Humble Bundle and Amazon Games have neither. Which storefronts the enrichment worker resolves follows from the definitions (`StoreLinkStorefronts`); the worker takes that list and the factory from `serve.go`, as it takes the adapter factory. The PlayStation Store resolver loads the user's token through `Load`. The resolvers themselves stay in `internal/services/storelink`, and the URL formats are unchanged.

The ownership is now a test (`internal/storefront/guard_test.go`):

- No non-test Go file outside the module has a string literal naming `storefront_credentials`. Struct tags are skipped. The one exception was `flagCredentialsError` in `internal/worker/tasks`, the health write above; it is gone (see the third update).
- The module links neither `internal/api`, `internal/worker/tasks` nor `internal/joblifecycle`.
- Not covered: reads of the model field `StorefrontCredentials` (the config handlers use it for `connected`, the sync dispatch passes the row to the adapter factory), test fixtures, migrations, and deletes of whole `user_sync_configs` rows (admin reset, user removal).

## Update: health moved in (#1410)

This amends "outside by design" above: the module now owns a Connection's health too. Health is whether a sync flagged the stored sign-in (`credentials_error`), whether the store is in an outage, and whether its scheduled syncs back off. It stays derived from the store's failed sync Jobs since its last successful fetch (`last_fetched_at`); there is no stored outage or back-off state.

- The sync worker records a successful fetch (`RecordFetch`, which also reports whether the fetch ended an outage, so `sync.recovered` is sent in the same transaction) and a credentials failure (`RecordCredentialsFailure`, which compares the stored sign-in in its `UPDATE`, #1347). It asks whether a failure's outage was already notified (`OutageAlreadyNotified`). The scheduler asks whether a store backs off (`Backoff`). Sending notifications stays in the worker, and Job status with `internal/joblifecycle`.
- The outage rule recognises a credentials failure by its Job's `error_code`, not its message. A migration gave the code to sync Jobs that failed for their credentials before the codes existed.
- The guard has no exceptions left, and it now also fails on a string literal naming `last_fetched_at`, or naming `credentials_error` unless the literal is exactly that word (a JSON key), outside the module.

## Update: Epic's metadata cache moved out of the sign-in (#1722)

This amends "the module stores and loads them unchanged" for Epic. Epic's stored sign-in had been legendary's whole config directory, including its per-game metadata cache, which since legendary 0.21 carries each game's achievement definitions. On a 558-game library that made one encrypted value of 30 MB, which every sync loaded, re-encrypted and sent back twice, inside an `UPDATE` that also compared against the old value.

- **The stored sign-in is the files the Epic package names as the sign-in**: `user.json` alone (`SplitSnapshot`). It is still stored whole, so the reason above for not typing it stands. legendary's other files are not kept: it refetches `assets.json` and rebuilds `entitlements.json` and `aliases.json`, and the first two list what the account owns, so they are not moved to the cache either.
- **The metadata cache lives in `epic_metadata_cache`**, one row per file, keyed by user and file name, unencrypted because it is public catalog data. The module is its only writer, and the guard now also fails on a string literal naming the table outside the module. A sync loads it and writes only the files a run added, rewrote or removed, in statements of at most 25 files. Disconnecting removes it, reconnecting keeps it, deleting the user cascades, and the admin reset removes every user's, since it keeps the admin account. The cache write is not conditional on the stored sign-in: rows a sync leaves after a disconnect are public data, and the next disconnect removes them.
- **An old full sign-in is moved on its first sync**, before legendary runs: its metadata files are written to the cache, replacing rows of the same name, and then `user.json` is stored alone under the usual compare-before-write rule.
- **Compare-before-write compares a hash.** The save of a refreshed sign-in and `RecordCredentialsFailure` compare a SHA-256 of the ciphertext the database computes with one computed in Go, so no query sends a stored ciphertext back. This holds for every storefront. Saving a store's sync settings (`HandleUpdateConfig`) names only the columns its upsert writes, so it does not send the sign-in back either.

Older versions read a sign-in without `metadata/` and refetch the metadata, so a rollback leaves every stored sign-in readable.

## Update: Epic's sign-in is typed and its metadata cache is gone (#2082)

This amends the stored shape for Epic and withdraws the update above. Epic sync no longer runs legendary: it asks Epic through the Go library `go-epicgames` ([ADR 0025](0025-storefront-clients-live-in-their-own-repositories.md)).

- **The stored sign-in is the library's sign-in**, Epic's own answer to a sign-in or a renewal, stored as the Epic package's `SignIn` type. The reason for not typing it is gone: there is no tool whose files the value must carry. A sync that had to renew the sign-in stores the new one before it goes on.
- **`epic_metadata_cache` is dropped.** A sync reads the library from Epic each time and keeps nothing between runs, so the module no longer writes that table and the guard no longer names it.
- **A sign-in stored before the switch is not converted.** It decodes to a sign-in without a refresh token, which a sync reports as an ordinary credentials failure: the user connects Epic again, once.
- **Epic has no disconnect of its own.** With no legendary files to remove, it uses the common one (`DisconnectEpicGamesStore` is gone), and Epic can no longer be disabled on a server: it needs nothing installed.

A rollback to a version that ran legendary cannot read the new sign-in, so Epic sync fails there until the user connects again.

## Update: Amazon's sign-in is typed (#2083)

This amends the stored shape for Amazon, as the update above did for Epic. Amazon Games sync no longer runs nile: it asks Amazon through the Go library `go-amazongames` ([ADR 0025](0025-storefront-clients-live-in-their-own-repositories.md)). No storefront's stored sign-in is opaque any more.

- **The stored sign-in is the library's sign-in**, stored as the Amazon package's `SignIn` type. A sync that had to renew it stores the new one before it goes on.
- **A sign-in stored before the switch is not converted.** It decodes to a sign-in without a refresh token, which a sync reports as an ordinary credentials failure: the user connects Amazon again, once. Disconnecting one cannot deregister the device nile registered.
- **No storefront can be disabled on a server.** Amazon was the last that needed something installed, so a Connection's status has no `disabled`, and a sync may start whenever a sign-in is stored.
- **Amazon keeps its own disconnect** (`DisconnectAmazonGames`), which deregisters the device in the background.

A rollback to a version that ran nile cannot read the new sign-in, so Amazon sync fails there until the user connects again.
