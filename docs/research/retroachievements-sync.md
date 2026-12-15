# RetroAchievements sync: research

Research for [#1877](https://github.com/drzero42/nexorious/issues/1877): how a headless
Nexorious server could bring in a user's play history from RetroAchievements (RA), and what in
Nexorious it would map onto. Gathered 2026-12-15 from RA's API docs, docs site and server source
(RAWeb), IGDB's API docs, and the source of the projects named below. Nothing was tried against
a real account.

itch.io, the other source the issue asks for, has its own note:
[itch.io library sync](itchio-library-sync.md). Whether and how the two overlap is in
[itch.io and RetroAchievements: overlap](itchio-retroachievements-overlap.md); settle that
before implementing either.

Markers used below:

- **[doc]**: stated in RA's or IGDB's own documentation or terms.
- **[code]**: verified by reading the source at the linked commit.
- **[reported]**: stated by another project, a forum post or a search result, not checked here.
- **[inferred]**: my conclusion, not stated in any source.

Pinned commits: RetroAchievements/RAWeb `96dcf7aa53e5`, RetroAchievements/api-docs
`bde28a2a2c4f`, RetroAchievements/api-js `e6393ac2c163`, RetroAchievements/docs `378013658b66`,
RetroAchievements/rcheevos `1376722fa59c`, rommapp/romm `cfb011be1119`,
Lacro59/playnite-successstory-plugin `36a09ba06e1e`, joshraphael/go-retroachievements
`339f1cf09c27`.

## Summary and recommendation

**RetroAchievements is not a storefront.** It records games the user *played* in an
RA-enabled emulator, never what they own **[inferred]**. Its useful data is play state:

- last played;
- achievements unlocked out of the total;
- beaten, completed or mastered awards;
- playtime in seconds.

The API is read-only. The key never expires and can read any user's public data **[code]**.
But RA's rules require every request to use *that user's own* key, never a shared one
**[code]**, so it would be a per-user credential like a Connection. As a Sync it would turn
"played" into a Copy with an Ownership status that nobody knows. Its awards are the "stronger
signal" that [ADR 0005](../adr/0005-no-completion-inferred-from-playtime.md) asks for before
Nexorious sets a finished Play status. Nothing in Nexorious today writes a Play status from an
outside source, though.

Recommendation: treat **RetroAchievements as a design question for the maintainer** before any
code: a Sync that creates Copies, an enrichment of existing Games, or an Import. See
[Fit with Nexorious](#fit-with-nexorious) and [Open questions](#open-questions). Where an
enrichment would attach depends on the
[overlap with itch.io](itchio-retroachievements-overlap.md).

Claims in the issue that turned out wrong or partly wrong:

- `API_GetUserCompletionProgress` is not "every game a user has played". It leaves out games
  with no achievement unlocked and games whose set has 5 or fewer achievements **[code]**.
- RA's Web API authenticates by the key alone. `u` names the user to read, not the caller
  **[code]**.

## Auth

- **The Web API key.** The user copies it from the "Keys" section of their settings and sends
  it as `?y=` (V1) **[doc]**
  ([getting-started.md](https://github.com/RetroAchievements/api-docs/blob/bde28a2a2c4fa911ca03863fdc19d52bf30a7f53/docs/getting-started.md#L7-L17)).
  - The server checks only the key, against the `web_api_key` column. It is separate from the
    emulator's Connect token **[code]**
    ([config/auth.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/config/auth.php#L46-L67)).
  - The `z` username that the official JS client sends is not checked **[code]**
    ([api-js buildRequestUrl.ts](https://github.com/RetroAchievements/api-js/blob/e6393ac2c1632db4f117508f96d9e4856ad8adeb/src/utils/internal/buildRequestUrl.ts#L14-L19)).
  - The V2 API takes it in an `X-API-Key` header instead **[code]**.
- **Lifetime.** The key is a random 32-character string made at email verification. It never
  expires, and "Reset Web API Key" replaces it **[code]**
  ([user-auth.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Helpers/database/user-auth.php#L75-L88),
  [ManageWebApiKey.tsx](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/resources/js/features/settings/components/KeysSectionCard/ManageWebApiKey.tsx#L35-L104)).
- **Read-only.** Every V1 endpoint is a reader, and V1 is frozen to bug fixes **[code]**
  ([CODE_FREEZE.md](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/API/CODE_FREEZE.md)).
- **Any key reads any user.** Users are looked up by username or ULID with no privacy check;
  RA has no private profiles. Only banned users answer 404 **[code]**
  ([FindUserByIdentifierAction.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Actions/FindUserByIdentifierAction.php#L11-L28),
  [BlockBannedUserRequests.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Api/Middleware/BlockBannedUserRequests.php#L19-L38)).
  - So the stored key is a low-value secret: it reads data that is public anyway **[inferred]**.
  - But it travels in the V1 query string, where proxies log it **[inferred]**.
- **Per-user keys are required.** RA's rules for integrations state: "All API requests must be
  made per-user with that user's own credentials. Never route traffic through a shared or bot
  account" **[code]**
  ([llms.txt](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/llms.txt#L9-L23)).
  - RomM's one server-wide key with a per-user username breaks this rule (see
    [Prior art](#prior-art)).
  - For Nexorious each user would paste their own key, as with Steam **[inferred]**.
- **Query by ULID, not username.** Usernames can change, so the docs advise the ULID, which
  `API_GetUserProfile` returns **[doc]**
  ([get-user-completion-progress.md](https://github.com/RetroAchievements/api-docs/blob/bde28a2a2c4fa911ca03863fdc19d52bf30a7f53/docs/v1/get-user-completion-progress.md#L22-L31)).
- **OAuth exists in the source but is not public.** It uses scopes `data:read`, `follows:read`
  and `game-lists:read`, with 15-day access and 30-day refresh tokens. It sits behind a
  `FEATURE_OAUTH` flag that defaults to off **[code]**
  ([AuthServiceProvider.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Providers/AuthServiceProvider.php#L48-L61),
  [config/feature.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/config/feature.php#L8)).
  The public docs do not mention it.

## Endpoints for a user's games

- **`API_GetUserCompletionProgress`**:
  `https://retroachievements.org/API/API_GetUserCompletionProgress.php?u=&y=&c=&o=` **[code]**
  ([source](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/API/API_GetUserCompletionProgress.php#L3-L99)).
  - Paging: `c` is the page size (default 100, max 500) and `o` the offset.
  - It returns `{Count, Total, Results[]}`. Each result has `GameID`, `Title`, `ImageIcon`,
    `ConsoleID`, `ConsoleName`, `MaxPossible`, `NumAwarded`, `NumAwardedHardcore`,
    `MostRecentAwardedDate`, `HighestAwardKind` (`mastered`, `completed`, `beaten-hardcore`,
    `beaten-softcore` or null) and `HighestAwardDate`.
  - **It leaves out** **[code]**:
    - games with no achievement unlocked (`NumAwarded !== 0`,
      [PlayerProgressionService.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Platform/Services/PlayerProgressionService.php#L112-L120));
    - games whose set has 5 or fewer published achievements (`achievements_published > 5`,
      [player-game.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Helpers/database/player-game.php#L400-L443));
    - the Hubs and Events pseudo-systems.
- **`API_GetUserRecentlyPlayedGames`**: `?u=&c=&o=`, with at most 50 per page **[code]**
  ([source](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/API/API_GetUserRecentlyPlayedGames.php#L3-L66)).
  - It has `LastPlayed` (no time zone given), the console, images and achievement and score
    counts.
  - It has no unlock filter, so paging through it with `o` gives every game the user has
    started **[code]** **[inferred]**.
- **Playtime.**
  - `API_GetGameInfoAndUserProgress?g=&u=&a=1` returns `UserTotalPlaytime` in seconds and the
    highest award, one game per call **[code]**
    ([source](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/API/API_GetGameInfoAndUserProgress.php#L22-L99)).
  - The value is summed from the user's play sessions, the game's subsets included **[code]**.
- **The V2 API.**
  - `GET https://api.retroachievements.org/v2/users/{user}/player-games` lists a user's games,
    50 a page **[code]**
    ([PlayerGameSchema.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Api/V2/PlayerGames/PlayerGameSchema.php#L41-L138)).
  - Fields: `lastPlayedAt`, `firstUnlockAt`, `lastUnlockAt`, `beatenAt`, `beatenHardcoreAt`,
    `playtimeTotalSeconds` and the user's time to beat, with the game and its achievement sets
    as relations.
  - Limit: 60 requests a minute **[code]**
    ([config/api.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/config/api.php#L49-L52)).
  - It is live (it answers 401 without a key) but missing from the public docs, so it may
    change without notice **[inferred]**.
- **No records without an achievement set.** RA tracks only games it recognises by hash and
  that have a set. A game the user plays with no set, or outside an RA-enabled emulator, leaves
  no record anywhere **[inferred]**.

## What the awards mean

- **Beaten**: all progression-typed achievements and any win-condition achievement are
  unlocked **[doc]**
  ([progression-and-win-condition-guidelines.md](https://github.com/RetroAchievements/docs/blob/378013658b66fa80239776edee0b09e72f7e2f2d/docs/guidelines/content/progression-and-win-condition-guidelines.md#L8-L11)).
- **Completed** and **mastered**: every core achievement is unlocked, in softcore and hardcore
  respectively, for a set of at least 6 achievements **[code]**
  ([PlayerProgressionService.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Platform/Services/PlayerProgressionService.php#L79-L89)).
- **The words collide with Nexorious's Play statuses.** Nexorious's *Mastered* means "finished
  the main story and all side quests". *Dominated* means "Mastered and earned every
  trophy/achievement (100%)" ([user guide](../user-guide.md)).
  - So the nearest mappings are RA beaten → Completed and RA completed or mastered → Dominated,
    not RA mastered → Mastered **[inferred]**.
  - An RA unlock or a last-played date → In Progress is what sync already does for playtime
    ([docs/sync.md](../sync.md#play-status)).

## Rate limits and terms

- **Rate limits.** The docs give no number: "Rate limiting is enabled", "Just because you
  can… does not mean that you should", and cache static data **[doc]**
  ([index.md](https://github.com/RetroAchievements/api-docs/blob/bde28a2a2c4fa911ca03863fdc19d52bf30a7f53/docs/index.md#L23-L39)).
  - RAWeb has no app-level throttle on V1, so the limit sits in front of the app **[code]**
    **[inferred]**. V2 allows 60 requests a minute **[code]**.
- **Rules for integrations** **[code]**
  ([llms.txt](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/llms.txt#L9-L23)):
  - use the public Web API, never the emulator Connect API;
  - make every request with the user's own credentials;
  - do not sell access or put it behind a paid tier;
  - identify the client "with a unique and descriptive User-Agent header";
  - do not cache achievement trigger logic.
- **Terms.** The terms page source allows reusing achievement titles and descriptions in
  "tracking sites or community tools" **[code]**
  ([terms.tsx](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/resources/js/pages/terms.tsx#L129-L139)).
  The live page refused automated fetches, so the deployed text was not compared.

## Matching to IGDB and platforms

- **No cross-reference.** RA stores no IGDB or other cross-reference ids. Game data has title,
  console, publisher, developer, genre, release date and `ParentGameID` for subsets **[code]**
  ([Game.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Models/Game.php#L91-L111)).
- **IGDB.** The deprecated `category` enum has no RetroAchievements value **[doc]**
  ([IGDB](https://api-docs.igdb.com/#external-game)). Whether the newer `external_game_sources`
  table has one is unchecked.
- **Titles need cleaning before a search.** RA marks pages with prefixes `~Hack~`,
  `~Homebrew~`, `~Demo~`, `~Prototype~`, `~Unlicensed~` and `~Z~` (deprecated). Subsets end in
  `[Subset - …]`, and a region can follow in parentheses **[doc]**
  ([game-info-and-hub-guidelines.md](https://github.com/RetroAchievements/docs/blob/378013658b66fa80239776edee0b09e72f7e2f2d/docs/guidelines/content/game-info-and-hub-guidelines.md#L15-L35)).
  - Nexorious's `matching.NormalizeTitle` handles none of these **[code]**
    ([go doc ./internal/services/matching](../../internal/services/matching)).
  - Hacks and most homebrew are not in IGDB, so they would end in Pending review **[inferred]**.
- **Console ids** are rcheevos' `RC_CONSOLE_*`: 1 to 82, plus Hubs 100, Events 101 and
  Standalone 102 **[code]**
  ([rc_consoles.h](https://github.com/RetroAchievements/rcheevos/blob/1376722fa59c223a7e7e79edc978e1c5fb6f74aa/include/rc_consoles.h#L15-L101)).
  - They include Arcade, MS-DOS, PC-8800, MSX, Atari, PC Engine, Neo Geo and the homebrew
    systems Arduboy (71), WASM-4 (72) and Uzebox (80) **[code]**
    ([System.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Models/System.php#L108-L123)).
  - Nexorious seeds 31 Platforms. The retro ones are NES, SNES, Nintendo 64, GameCube, Game Boy,
    Game Boy Color, Game Boy Advance, DS, PlayStation, PlayStation 2, Genesis / Mega Drive and
    Dreamcast. Atari, PC Engine, Master System, Game Gear, Neo Geo, MSX, arcade and the rest are
    missing **[code]**
    ([baseline migration](../../internal/db/migrations/20260620000001_baseline.tx.up.sql)).
  - A Copy's platform is a foreign key to `platforms` ([AGENTS.md](../../AGENTS.md)), and the
    Import rules leave a Copy out on an unknown platform **[code]**
    ([ADR 0013](../adr/0013-one-owner-for-import.md)).
  - So an RA source needs a hand-made console → Platform table, and either new seeded
    Platforms or a rule for consoles with none **[inferred]**.
- **Hashes are useless here.** They identify ROM files (`API_GetGameHashes`). Nexorious holds
  no ROM files, so they do not help it **[inferred]**. Playnite's SuccessStory uses them only
  to recognise local ROMs **[code]**.

## Prior art

| Project | Credential | Endpoints | Notes | Source |
|---|---|---|---|---|
| api-js (official) | user's key (`y`) + username (`z`) | All V1 | User-Agent `RetroAchievements-api-js/<ver>` | [getUserCompletionProgress.ts](https://github.com/RetroAchievements/api-js/blob/e6393ac2c1632db4f117508f96d9e4856ad8adeb/src/user/getUserCompletionProgress.ts#L57-L80) **[code]** |
| RomM | **one server-wide key**, per-user `ra_username` | `GetUserCompletionProgress` 500 a page, then `GetGameInfoAndUserProgress` per game | At most 4 requests a second, halved on 429; breaks RA's per-user rule | [retroachievements.py](https://github.com/rommapp/romm/blob/cfb011be111913e8e81c7ef86e10d396f9d75f39/backend/adapters/services/retroachievements.py#L24-L74) **[code]** |
| Playnite SuccessStory | user's own key | `GetConsoleIDs`, `GetGameList` (hashes), `GetGameInfoAndUserProgress` | Matches local ROMs by MD5 | [RetroAchievements.cs](https://github.com/Lacro59/playnite-successstory-plugin/blob/36a09ba06e1e4875d6f7fc1ce5c832f37681d87f/source/Clients/RetroAchievements.cs#L35-L180) **[code]** |
| go-retroachievements | user's key | Most V1 | Unofficial, MIT; see below | [client.go](https://github.com/joshraphael/go-retroachievements/blob/339f1cf09c274aa621e4000eec18cbd69edd76b4/client.go#L15-L89) **[code]** |

## Use a library or write a client?

RA's GitHub organisation has API clients for TypeScript
([api-js](https://github.com/RetroAchievements/api-js)), PHP, Kotlin, Python and Java, but none
for Go **[code]**. The one Go module found is the unofficial
[joshraphael/go-retroachievements](https://github.com/joshraphael/go-retroachievements).

### Option A: use go-retroachievements

- **Small and lean.** MIT-licensed; its only requirement is `testify`, for tests **[code]**
  ([go.mod](https://github.com/joshraphael/go-retroachievements/blob/339f1cf09c274aa621e4000eec18cbd69edd76b4/go.mod)).
- **It covers the V1 endpoints we need.** `GetUserCompletionProgress`,
  `GetUserRecentlyPlayedGames` and `GetGameInfoAndUserProgress`, with typed results including
  `HighestAwardKind` **[code]**
  ([user.go](https://github.com/joshraphael/go-retroachievements/blob/339f1cf09c274aa621e4000eec18cbd69edd76b4/user.go),
  [models/user.go](https://github.com/joshraphael/go-retroachievements/blob/339f1cf09c274aa621e4000eec18cbd69edd76b4/models/user.go)).
- **It fits our HTTP setup.** `New` takes a `ClientConfig` with a `UserAgent`, and the
  `HttpClient` option sets the `http.Client` **[code]**
  ([client.go](https://github.com/joshraphael/go-retroachievements/blob/339f1cf09c274aa621e4000eec18cbd69edd76b4/client.go#L15-L89)).
  So RA's User-Agent rule can be met. Its default `http.Client` has no timeout **[code]**, so
  we would always pass our own.
- **Its calls take no `context.Context`** **[code]** (user.go above), so a cancelled Job or a
  shutdown cannot stop a request in flight; only the `http.Client` timeout would.
- **It drops playtime.** No model in the module has a playtime field, so
  `UserTotalPlaytime` would be lost **[code]** (searched at the pinned commit).
- **No V2 API** **[code]**.
- **It also wraps the emulator Connect API** (`connect.go`), which RA's rules forbid
  integrations from using **[code]**. We would not call it, but it is in the dependency.
- **Single maintainer, quiet.** 3 stars, last commit 2025-07-05 **[code]**. RA has changed
  the API since, at least by adding playtime **[inferred]**.

### Option B: write a thin client

- **Small.** Two or three V1 GETs with the user's key, paging by offset, or one V2 list if Q5
  chooses V2 **[inferred]**.
- **We control what RA requires**: a descriptive User-Agent and the user's own key on every
  request **[inferred]**.
- **We decode what we need**, playtime included, and nothing from the Connect API
  **[inferred]**.
- **We own keeping it current.** V1 is frozen to bug fixes, so its shape is unlikely to change
  **[code]**; V2 is undocumented and might **[inferred]**.
- api-js and go-retroachievements stay useful as references for request shapes and result
  types.

My leaning is option B **[inferred]**: the module would save little, misses playtime, and
depends on one inactive maintainer keeping up with an API whose rules we must follow.

## Fit with Nexorious

None of the existing shapes fits cleanly:

- **A Storefront Sync.** A Sync Acquires Games as Copies with an Ownership status
  ([GLOSSARY.md](../../GLOSSARY.md)). RA says *played*, not *owned*, and names no Storefront.
  Possible fixes, each a design choice **[inferred]**:
  - a Copy with no Storefront;
  - a new non-store "RetroAchievements" Storefront;
  - an Ownership status that does not exist yet.
  The sweep that marks games "Removed from storefront" would never fire, since RA history only
  grows.
- **An Import.** An Import source reads a file once
  ([internal/importer](../../internal/importer/doc.go)). RA is an API with a per-user key, so it
  would be a new kind of source. Repeating it is a Sync's job, not an Import's.
- **An enrichment.** It would update the Play status, playtime and achievement counts of Games
  the user already has. Nothing like it exists:
  - sync may only promote `not_started` to `in_progress` and never touches a status the user
    set ([docs/sync.md](../sync.md#play-status));
  - ADR 0005 forbids setting a finished status from playtime and asks for "a stronger signal".
    An RA beaten or mastery award is such a signal **[inferred]**;
  - setting a Finished status also takes the Game out of its Pools
    ([ADR 0012](../adr/0012-one-owner-for-pools.md)).
  - Which Games it attaches to is the [overlap question](itchio-retroachievements-overlap.md).
- **What maps cleanly** whichever shape is chosen:
  - `NumAwarded` / `MaxPossible` → `AchievementsUnlocked` / `AchievementsTotal`;
  - RA playtime (seconds) → hours played, which sync never lowers.
  These exist on `ExternalGameEntry` today **[code]**
  ([storefrontadapter.go](../../internal/services/storefrontadapter/storefrontadapter.go)).

## Open questions

For the maintainer:

1. **(Q1) Shape.** Sync with Copies, enrichment of existing Games, or not at all? If
   enrichment:
   - may it set a finished Play status?
   - only when the current status is `not_started` / `in_progress`?
   - with the user's opt-in?
2. **(Q2) Award mapping.** Beaten → Completed, and RA completed or mastered → Dominated? Should
   softcore count?
3. **(Q3) Which Games.** Only itch.io games, or any Game matched by IGDB game and Platform? See
   [itch.io and RetroAchievements: overlap](itchio-retroachievements-overlap.md).
4. **(Q4) Consoles without a Platform.** Seed more retro Platforms, or skip those records?
5. **(Q5) V1 or V2.** V2 (playtime in one list) is undocumented. Use it, or V1 with one call per
   game for playtime?
6. **(Q6) Library.** go-retroachievements or our own client (see
   [Use a library or write a client?](#use-a-library-or-write-a-client))?

The issue reporter offered to test against their own accounts. These would answer the rest:

1. How many games does `API_GetUserRecentlyPlayedGames`, paged, return against
   `API_GetUserCompletionProgress`? The difference is the games left out of the latter.
2. Does `/v2/users/{ulid}/player-games` with `X-API-Key` return `playtimeTotalSeconds` for
   their games, and does it match the site?
3. Of their RA games, how many does an IGDB title search with the console's platform find?
4. With an IGDB client: is there a RetroAchievements source in `external_game_sources` at all?

## Sources

RetroAchievements:

- [API docs](https://api-docs.retroachievements.org/) (source: RetroAchievements/api-docs at
  `bde28a2a2c4f`)
- [Game identification](https://docs.retroachievements.org/developer-docs/game-identification.html),
  RetroAchievements/docs at `378013658b66`
- RetroAchievements/RAWeb at `96dcf7aa53e5`: `public/API/`, `public/llms.txt`,
  `public/openapi/v2.json`, `app/Api/V2/PlayerGames/`, `app/Models/`, `config/`,
  `resources/js/pages/terms.tsx`
- RetroAchievements/rcheevos at `1376722fa59c`: `include/rc_consoles.h`
- RetroAchievements/api-js at `e6393ac2c163`
- rommapp/romm at `cfb011be1119`; Lacro59/playnite-successstory-plugin at `36a09ba06e1e`;
  joshraphael/go-retroachievements at `339f1cf09c27` (`go.mod`, `client.go`, `user.go`,
  `models/`, `connect.go`)

IGDB:

- [IGDB API docs, External Game](https://api-docs.igdb.com/#external-game)

Nexorious (at `9a4fab6f`): `internal/services/storefrontadapter`, `internal/services/matching`,
`internal/importer`, `internal/worker/tasks/sync.go`, `docs/sync.md`, `GLOSSARY.md`,
ADRs 0005, 0012 and 0013.
