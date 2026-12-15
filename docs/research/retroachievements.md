# RetroAchievements: research

Research for [#1877](https://github.com/drzero42/nexorious/issues/1877): what RetroAchievements
(RA) could be in Nexorious (a source of Games, an enrichment of Games the user already has, or
something between), what its API gives a headless server, and what other routes exist for a
user's retro and emulated games. Gathered 2026-12-15 from the issue, RA's API docs, docs site
and server source (RAWeb), IGDB's API docs, the source and docs of the tools named below, and
the Nexorious code. Nothing was tried against a real account.

itch.io, the other source the issue asks for, is independent of this one and has its own note:
[itch.io library sync](itchio-library-sync.md).

Markers used below:

- **[doc]**: stated in the project's own documentation or terms.
- **[code]**: verified by reading the source at the linked commit.
- **[reported]**: stated by a store listing, a search result or another project, not checked
  here.
- **[inferred]**: my conclusion, not stated in any source.

Pinned commits: RetroAchievements/RAWeb `96dcf7aa53e5`, RetroAchievements/api-docs
`bde28a2a2c4f`, RetroAchievements/api-js `e6393ac2c163`, RetroAchievements/docs `378013658b66`,
RetroAchievements/rcheevos `1376722fa59c`, joshraphael/go-retroachievements `339f1cf09c27`,
rommapp/romm `cfb011be1119`, rommapp/docs `c53d0da682aa`,
Lacro59/playnite-successstory-plugin `36a09ba06e1e`, justin-delano/PlayniteAchievements
`3aa335410848`, JosefNemec/PlayniteExtensions `886468f65724`, JosefNemec/PlayniteAddonDatabase
`49c89c0f721f`, JosefNemec/Playnite `868b7cff3ec4`, Phalcode/gamevault-backend `6a1ca7644fa8`,
gaseous-project/gaseous-server `0d16034fa966`, gaseous-project/hasheous `03950f4e6d14`,
batocera-linux/batocera-emulationstation `2d5c861d0693`, es-de/emulationstation-de (GitLab)
`f2359702596b`, RetroDECK/Wiki `adc160dd9337`, libretro/RetroArch `625b09da51b3`,
libretro/docs `2ccb1c3311e8`, SteamGridDB/steam-rom-manager `a02608984941`,
hacan359/tonkatsu_box `182d7b1b9960`, Doezer/Questarr `3a6263d25a2a`. Nexorious at `5aed78ca`.
Line ranges in links were taken from clones at these commits; a sample was opened again before
writing, not every one.

## Summary

- **The issue asks for two independent sources.** No sentence in it relates itch.io to RA.
- **For RA the reporter asks for Games, not only for progress on Games.** The text is "importing
  played games with their console as the platform, and optionally mapping beaten/mastered to a
  completion status", with "an import option" as the fallback. An enrichment that only decorates
  Games already in the Library does not answer that.
- **The API is read-only and needs each user's own key.** The key never expires and reads any
  user's public data **[code]**, but RA's rules require every request to use that user's own
  key, never a shared one **[code]**. It would be a per-user credential.
- **RA can list what a user played, well enough to be a source.** One paged endpoint returns
  every game the user ever loaded in an RA-enabled emulator, with console and last-played date;
  others add achievement counts, awards with dates, and playtime **[code]**. A "Want to Play"
  list exists and the user's own key can read it **[code]**.
- **RA cannot say the user has a Copy.** It records play. Nexorious's Library is built on Copies
  with a Storefront and an Ownership status, and Library health flags a Game or Copy that lacks
  any of them **[code]**. That gap, not the API, is the real design question, and every other
  retro route meets it too.
- **No ROM manager or frontend checked creates games from an RA account.** Playnite's add-ons,
  RomM, LaunchBox and Batocera all decorate games they already have, matched by ROM hash. The
  tools that do create entries from RA are play trackers: tonkatsu_box **[code]**, GameTrack and
  Infinite Backlog **[reported]**.
- **Matching is by title and console.** IGDB's docs show no RetroAchievements id anywhere
  **[doc]**. RA hashes need the ROM file, which a Nexorious server never sees.
- **Other routes exist and some carry better data than RA.** RomM has a token-authenticated API
  that returns IGDB ids, IGDB platform ids, status and last played **[code]**. EmulationStation
  gamelists and RetroArch playlists are local files a user could upload. Nexorious's CSV Import
  already takes any of this once it is a table **[code]**.

The recommendation is in [Recommendation](#recommendation), separate from the findings.

## What the issue asks

The body, in the reporter's words (#1877, opened 2026-12-14; the bold is mine):

- Opening: "I'd like to request **two more sources to sync from**, if you think they fit the
  project."
- On RA's role: "For anyone who plays retro games through emulators, RetroAchievements … is
  effectively the "account" those games are tied to: it records what you've played,
  playtime-ish activity, and completion/mastery per game and console."
- On its shape: "This isn't a store, so it might fit better as a **play-history or progress
  source** than as "owned copies". Even just **importing played games with their console as the
  platform**, and optionally mapping beaten/mastered to a completion status, would make
  Nexorious a great home for an emulation library too."
- On the fallback: "I understand RetroAchievements isn't a purchase storefront, so if it doesn't
  fit how sync is designed, **an import option would also be great**."

The one comment is the maintainer's, promising to explore both.

What the text supports:

- **Two independent sources.** The sections are numbered 1 and 2 and each is argued on its own.
  itch.io is "the main gap in my collection" for indie and bundle games; RA is for "anyone who
  plays retro games through emulators". Nothing joins them: no shared games, no "RA progress on
  itch.io games".
- **RA as a source of Games.** "Importing played games with their console as the platform" asks
  for Games to appear in the Library, each with a Platform. "A great home for an emulation
  library" says the same. The Play status mapping is the optional part.
- **Not owned Copies.** The reporter already concedes RA does not prove ownership and does not
  ask for it.
- **Sync or Import, either.** The reporter does not ask that it repeat.

What the text does not say: whether the reporter's emulated games are already in Nexorious by
another route, and whether they want achievement counts shown. Those are questions for them
(see [Open questions](#open-questions)).

Claims in the issue that turned out wrong or partly wrong:

- `API_GetUserCompletionProgress` is not "every game a user has played". It leaves out games
  with no achievement unlocked and games whose set has 5 or fewer achievements, unless the game
  has an award **[code]**.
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
    [What comparable tools do](#what-comparable-tools-do)).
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

## What RetroAchievements gives per user

| Data | Endpoint | What it covers | Source |
|---|---|---|---|
| Every game loaded | `API_GetUserRecentlyPlayedGames` (`c` ≤ 50, `o`) | All `player_games` rows, newest first, no cap and no unlock filter; only Hubs and Events are left out. `GameID`, `ConsoleID`, `ConsoleName`, `Title`, `LastPlayed`, achievement counts | [user-activity.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Helpers/database/user-activity.php#L66-L89) **[code]** |
| Games with progress | `API_GetUserCompletionProgress` (`c` ≤ 500) | Only games with an unlock and a set of more than 5 achievements, plus games with an award. Counts, `HighestAwardKind`, `HighestAwardDate` | [PlayerProgressionService.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Platform/Services/PlayerProgressionService.php#L66-L213) **[code]** |
| Awards | `API_GetUserAwards` | One beaten and one mastery row per game at most, with `AwardedAt`, `ConsoleID`, and hardcore or softcore in `AwardDataExtra`. Hidden awards are left out | [API_GetUserAwards.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/API/API_GetUserAwards.php#L4-L102) **[code]** |
| Playtime | `API_GetGameInfoAndUserProgress` (one game per call), or V2 `player-games` | Seconds played; V2 also has `beatenAt`, `beatenHardcoreAt`, `firstUnlockAt`, `lastPlayedAt` | [PlayerGameSchema.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Api/V2/PlayerGames/PlayerGameSchema.php#L47-L137) **[code]** |
| Want to Play | `API_GetUserWantToPlayList` (`c` ≤ 500, `o`) | `ID`, `Title`, `ConsoleID`, `ConsoleName`, counts. No date added | [API_GetUserWantToPlayList.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/API/API_GetUserWantToPlayList.php#L32-L84) **[code]** |

### Endpoint details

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
  - A game with an award and no progress row is added back, with zero counts **[code]**
    (PlayerProgressionService.php above).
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
  - It is live (it answers 401 without a key). RAWeb ships an OpenAPI file for it
    (`public/openapi/v2.json`), but it is absent from api-docs, so it may change without
    notice **[inferred]**.

### What the records cover

- **Play is recorded without an achievement set.** Starting a session needs only a game entry
  that the ROM's hash is linked to; nothing checks for published achievements, and the session
  creates the `player_games` row **[code]**
  ([StartSessionAction.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Connect/Actions/StartSessionAction.php#L60-L104),
  [ResumePlayerSessionAction.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Platform/Actions/ResumePlayerSessionAction.php#L50-L56)).
  - A ROM whose hash RA does not know leaves no record **[code]**
    ([VirtualGameIdService.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Platform/Services/VirtualGameIdService.php#L17-L25)).
  - So the recently-played list also holds games opened once for a few seconds **[inferred]**.
- **Want to Play is private to the user and their mutual follows.** "Results will only be
  returned if the target user is yourself, or if both you and the target user follow each other"
  **[doc]**
  ([get-user-want-to-play-list.md](https://github.com/RetroAchievements/api-docs/blob/bde28a2a2c4fa911ca03863fdc19d52bf30a7f53/docs/v1/get-user-want-to-play-list.md#L7));
  the policy is `$user->is($targetUser) || $user->isFriendsWith($targetUser)` **[code]**
  ([UserGameListEntryPolicy.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Policies/UserGameListEntryPolicy.php#L39-L42)).
  - With the user's own key it works. This is one more reason a shared key would not.
  - The V2 form of the list refuses API keys and needs OAuth, which is not public **[code]**
    ([RequireOAuthTokenWithScope.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Api/Middleware/RequireOAuthTokenWithScope.php#L24-L36)).
- **Some games can never be "beaten".** A set with no progression or win-condition achievement
  has no beaten state **[code]**
  ([UpdatePlayerGameMetricsAction.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Platform/Actions/UpdatePlayerGameMetricsAction.php#L296-L306));
  subsets and test kits cannot have one either **[code]**
  ([Game.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Models/Game.php#L759-L769)).
  The absence of an award is not evidence the user did not finish the game **[inferred]**.
- **Not confirmed:** the time zone of V1 `LastPlayed` (formatted `Y-m-d H:i:s` with none given);
  whether `player_games` holds play from before that table existed (a
  `BackfillMissingPlayerGames` command exists and was not read); the V1 rate limit.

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

## What identifies a game, and how noisy the list is

- **RA game id and console id.** Each record has `GameID`, `ConsoleID` and a title. RA has no
  IGDB or other outside id (a search for "igdb" over RAWeb's `app/`, `config/`, `database/` and
  `public/API` finds nothing **[code]**).
- **One entry per game per system is the rule.** "Our standard is **one entry per game per
  system**"; revisions and "alternate regions" share it **[doc]**
  ([working-with-the-right-rom.md](https://github.com/RetroAchievements/docs/blob/378013658b66fa80239776edee0b09e72f7e2f2d/docs/guidelines/content/working-with-the-right-rom.md#L12-L136)).
  - Exceptions are "extremely rare" regional splits, marked by a region in the title, as in
    "Ecco the Dolphin (Japan)" **[doc]**
    ([game-info-and-hub-guidelines.md](https://github.com/RetroAchievements/docs/blob/378013658b66fa80239776edee0b09e72f7e2f2d/docs/guidelines/content/game-info-and-hub-guidelines.md#L21)).
  - Parallel releases such as paired Pokémon versions each get their own entry **[doc]**
    ([games-with-parallel-releases.md](https://github.com/RetroAchievements/docs/blob/378013658b66fa80239776edee0b09e72f7e2f2d/docs/guidelines/content/games-with-parallel-releases.md#L8-L21)).
  - A port to another console is another entry, by the same rule.
- **Subsets are separate game entries.** A subset keeps its own game row, titled
  `… [Subset - Name]` **[code]**
  ([ResolveBackingGameForAchievementSetAction.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Platform/Actions/ResolveBackingGameForAchievementSetAction.php#L12-L20)).
  - An unlock in a subset creates a `player_games` row for the subset's own game **[code]**
    ([UnlockPlayerAchievementAction.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Platform/Actions/UnlockPlayerAchievementAction.php#L70-L76)),
    so subsets show up in a user's lists as extra entries **[inferred]**.
  - `ParentGameID` is returned only by `API_GetGameExtended` and
    `API_GetGameInfoAndUserProgress`. In the per-user lists the title suffix is the only mark
    **[code]**.
- **Hacks, homebrew, demos, prototypes, test kits and unlicensed games are separate entries
  told apart only by a title prefix**: `~Hack~`, `~Homebrew~`, `~Demo~`, `~Prototype~`,
  `~Test Kit~`, `~Unlicensed~`, and `~Z~` for deprecated pages **[doc]**
  ([game-info-and-hub-guidelines.md](https://github.com/RetroAchievements/docs/blob/378013658b66fa80239776edee0b09e72f7e2f2d/docs/guidelines/content/game-info-and-hub-guidelines.md#L28-L35)).
  Translations and cosmetic hacks are extra hashes on the base entry, not entries **[doc]**
  ([achievements-for-rom-hacks.md](https://github.com/RetroAchievements/docs/blob/378013658b66fa80239776edee0b09e72f7e2f2d/docs/guidelines/content/achievements-for-rom-hacks.md#L55-L67)).
- **How much of a user's list this is, is unknown.** No primary source gives counts of subsets
  or hacks, and it depends on what the user plays. Only a real account can show it.
- **Hashes do not help a server.** RA's hash is computed from the ROM file, by a method that
  differs per console **[doc]**
  ([game-identification.md](https://github.com/RetroAchievements/docs/blob/378013658b66fa80239776edee0b09e72f7e2f2d/docs/developer-docs/game-identification.md)).
  The Web API has no hash-to-game lookup; that exists only in the emulator Connect API, which
  integrations may not use **[code]**
  ([llms.txt](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/llms.txt#L9-L23)).
  A tool with the ROMs would build its own index from `API_GetGameList?h=1` per console, as
  RomM and SuccessStory do **[code]**.

## Mapping to IGDB and to Platforms

- **IGDB documents no RetroAchievements id.** The string "retroachievements" does not occur in
  IGDB's API docs page. The (deprecated) External Game `category` enum and Website `category`
  enum list 20 and 18 services, RA not among them **[doc]**
  ([External Game](https://api-docs.igdb.com/#external-game),
  [Website](https://api-docs.igdb.com/#website)).
  - The tables that replace those enums, `external_game_sources` and `website_types`, are
    documented by their fields only, not their rows. Whether either has a RetroAchievements row
    could not be confirmed without IGDB credentials.
  - IGDB has no ROM or hash lookup either **[doc]**.
- **So matching is title plus console**, through the existing IGDB title search with the
  Platform's IGDB platform id, and the shared `matching.Decide` gate **[code]**
  ([internal/worker/tasks/sync.go](../../internal/worker/tasks/sync.go),
  [internal/services/matching](../../internal/services/matching/normalize.go)).
  - `NormalizeTitle` strips none of RA's prefixes, the subset suffix or a region **[code]**.
    Cleaning them is new work.
  - tonkatsu_box does exactly this: a static RA console → IGDB platform table, an IGDB title
    search with that platform, then without it **[code]**
    ([ra_to_igdb_mapper.dart](https://github.com/hacan359/tonkatsu_box/blob/182d7b1b9960ccb14ec39b053e989a1cfaf2c748/lib/core/services/ra_to_igdb_mapper.dart#L13-L109)).
  - Hacks and most homebrew are not in IGDB and would go to Pending review **[inferred]**.
- **Platforms cover the common consoles only.** Nexorious seeds 31 Platforms **[code]**
  ([baseline migration, lines 467-497](../../internal/db/migrations/20260620000001_baseline.tx.up.sql)).
  RA has 82 console ids **[code]**
  ([rc_consoles.h](https://github.com/RetroAchievements/rcheevos/blob/1376722fa59c223a7e7e79edc978e1c5fb6f74aa/include/rc_consoles.h#L15-L101)).
  - The ids are rcheevos' `RC_CONSOLE_*`: 1 to 82, plus Hubs 100, Events 101 and Standalone
    102. They include the homebrew systems Arduboy (71), WASM-4 (72) and Uzebox (80)
    **[code]**
    ([System.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Models/System.php#L108-L123)).
  - With a seeded Platform: Genesis / Mega Drive, Nintendo 64, SNES, Game Boy, Game Boy Color,
    Game Boy Advance, NES, PlayStation, PlayStation 2, PSP, GameCube, Nintendo DS and
    Dreamcast (and Wii, Wii U, Xbox and 3DS, which RA lists but marks inactive in its seed
    data, [config/systems.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/config/systems.php)).
  - Without one: Master System, Game Gear, Sega CD, 32X, Saturn, PC Engine and its CD, Neo Geo
    Pocket, Neo Geo CD, Atari 2600/7800/Lynx/Jaguar, Arcade, MSX, 3DO, WonderSwan, Virtual Boy,
    ColecoVision, Intellivision, Famicom Disk System, DSi, the homebrew systems and more.
  - Platforms are seeded by migration; the API only reads them **[code]**
    ([internal/api/router.go:414-421](../../internal/api/router.go)).
  - A sync's External game on an unknown platform fails its write on the
    `external_game_platforms → platforms(name)` foreign key and is skipped with a warning
    **[code]** ([internal/worker/tasks/sync.go:193-215](../../internal/worker/tasks/sync.go)).
    An Import leaves that Copy out **[code]**
    ([internal/importer/rules.go:24](../../internal/importer/rules.go)).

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

- **Small.** Two or three V1 GETs with the user's key, paging by offset, or one V2 list if Q8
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

## What Nexorious has today

- **A Library Game is expected to have a Copy, and a Copy a Storefront and an Ownership
  status.** The columns allow less: `storefront` and `ownership_status` are nullable **[code]**
  ([baseline migration, lines 186-199](../../internal/db/migrations/20260620000001_baseline.tx.up.sql)).
  But Library health has four Inconsistency Checks on exactly this **[code]**
  ([internal/librarysmells/detectors.go](../../internal/librarysmells/detectors.go)):
  - "Orphan game": a Game in the Library with no Copy (line 11);
  - "Storefront-less platform": a Copy with no Storefront (line 38);
  - "Missing ownership status" (line 63);
  - "Invalid storefront for platform": a pair not in `platform_storefronts` (line 150).
- **Ownership status has five values**: owned, borrowed, rented, subscription, no longer owned
  **[code]** ([internal/enum/enum.go](../../internal/enum/enum.go)). None means "played,
  ownership not known". A new value needs a migration that widens two check constraints
  **[code]**
  ([20261128000002_ownership_status_check](../../internal/db/migrations/20261128000002_ownership_status_check.tx.up.sql)).
- **The retro Platforms default to the Physical Storefront** and are linked to no other
  **[code]** (baseline migration, lines 480-497 and the `platform_storefronts` rows).
- **A Copy is unique per Game, Platform and Storefront** **[code]**
  (`user_game_platforms_uniq`, baseline migration line 365). A sync's Copy carries the
  storefront of its Connection, so the same Game on the same Platform from a second source is
  a second Copy.
- **A sync source must provide**, per game: an External id, a title, Platforms as seeded slugs,
  and an Ownership status; optionally hours and achievement counts **[code]**
  ([storefrontadapter.go](../../internal/services/storefrontadapter/storefrontadapter.go)).
  The source is a slug in the storefront registry with a stored Connection **[code]**
  ([internal/storefront/adapters.go](../../internal/storefront/adapters.go)).
- **Two RA values map onto fields a sync entry already has**: `NumAwarded` / `MaxPossible` →
  `AchievementsUnlocked` / `AchievementsTotal`, and playtime in seconds → hours played, which
  sync never lowers **[code]** (storefrontadapter.go above).
- **Achievement counts exist, as two numbers on a Copy.** `achievements_unlocked` and
  `achievements_total` were added for Steam (#1142) and Epic (#1703) **[code]**
  ([20260622000002_add_achievement_counts](../../internal/db/migrations/20260622000002_add_achievement_counts.tx.up.sql),
  [models.go:92-93](../../internal/db/models/models.go)).
  - Only the sync path writes them **[code]**
    ([internal/usergame/types.go:43-46](../../internal/usergame/types.go)). The Import model has
    no field for them **[code]**
    ([importmodel](../../internal/services/importmodel/model.go)), nor does the export
    format ([import-export-format.md](../import-export-format.md)).
  - There is no per-achievement data, no award, and no last-played date on a Game or Copy.
- **Nothing enriches a user's Games from a source that is not their Storefront.** What exists
  is IGDB metadata and store links, which are catalogue data, and the sync itself. No issue
  proposes one: searches for "retroachievements", "achievements", "emulat" and "ROM" find only
  #1877 and the Steam and Epic achievement issues.
- **Play status from outside is limited to one promotion.** Sync and every Acquire promote
  `not_started` to `in_progress` when hours are above zero, and nothing else **[code]**
  ([internal/usergame/promote.go:20](../../internal/usergame/promote.go),
  [docs/sync.md](../sync.md#play-status)). An Import sets a Play status only on a Game it
  creates and leaves an existing Game untouched **[code]**
  ([internal/usergame/types.go:19-23](../../internal/usergame/types.go)).
  [ADR 0005](../adr/0005-no-completion-inferred-from-playtime.md) asks for "a stronger signal
  than playtime" before anything sets a finished status.
- **An Import already claims ownership it cannot know.** A Copy imported with no Ownership
  status becomes owned **[code]**
  ([internal/importer/rules.go:73-84](../../internal/importer/rules.go)). A Grouvee or
  Completionator import of "played" games does this today.

## The options

### A. RA as a library source

RA becomes a source that creates Games. Two ways to build it.

**A1. As a Sync, with RA in the storefront registry.**

- *Needs from RA:* the recently-played list (every game) or completion progress (games with
  progress); optionally awards and playtime. All read with the user's own key.
- *Needs from Nexorious:*
  - a `retroachievements` row in `storefronts`, a Connection type and an adapter;
  - a console → Platform table, and more seeded Platforms or a rule to skip the rest;
  - `platform_storefronts` rows for every retro Platform, or each Copy is flagged "Invalid
    storefront for platform";
  - title cleaning for prefixes, subset suffixes and regions;
  - an answer for the Ownership status an adapter must give.
- *Costs and failure modes:*
  - **A Storefront that is not where a Copy came from.** The glossary defines Storefront as
    "where a Copy came from". RA is where it was played. The Storefront filter, the sync page
    and "Removed from storefront" would all carry a non-store.
  - **Duplicate Copies.** A user who already has "Super Metroid, SNES, Physical" gets a second
    Copy "SNES, RetroAchievements", because a Copy is unique per Storefront.
  - **A false Ownership status.** Every value available says something about ownership. The
    reporter says "owned copies" is the wrong idea.
  - **Noise in Pending review.** Hacks, homebrew, subsets and split regions arrive as their own
    External games. A subset with its suffix stripped becomes a Same-title game and takes its
    base game's Decision as an Edition **[inferred]**, which is the right outcome; one left
    uncleaned goes to review.
  - **Same-title games across consoles.** RA's entry for a game on NES and its entry on SNES
    share a title. A sync gives the second the first's Match by Precedent (same user,
    storefront and title). Mostly right, since IGDB lists a game once across platforms; wrong
    where two different games share a name **[inferred]**. This is existing sync behaviour.
  - **The availability sweep never fires**, since RA history only grows. Harmless.
  - **Games opened once** are in the recently-played list. Completion progress avoids them but
    drops sets of 5 or fewer and games with no unlock.

**A2. As an Import that fetches instead of reading a file.**

- *Needs from RA:* the same lists, read once.
- *Needs from Nexorious:*
  - an Import source whose input is a username and key, not an upload. Today a source is a
    `Mapper` over file bytes **[code]** ([internal/importer/sources.go](../../internal/importer/sources.go));
  - the same console → Platform table and title cleaning;
  - a place for the key: used once and dropped, or stored.
- *What it reuses:* Job items, Pending review, Skip, and the per-field rules. Play status from
  an award and hours from playtime fit the Import model as it is. A Game the user already has
  is merged and its Play status left alone.
- *Costs and failure modes:*
  - **It does not repeat.** The reporter accepts that ("an import option would also be
    great"), but progress goes stale. Running it again merges Copies and raises hours, and does
    not update a Play status.
  - **Copies arrive owned, with no Storefront**, as with any tracker import. Each is then
    flagged "Storefront-less platform".
  - **A console with no Platform loses its Copy**, and the Game arrives as an "Orphan game".
  - **No achievement counts**, unless the Import model gains them.
  - The Skip of an Import does not stand for later runs, unlike a sync's.

**Want to Play.** In either form the Want to Play list could feed the Wishlist. The fit is
loose: the Wishlist is "Games a user wants but has not Acquired", and an RA user can want to
play a cartridge they own. A Pool is nearer in meaning, but an Import creates Pools only from a
Nexorious export.

### B. RA as an enrichment only

RA attaches progress to Games the user already has, however they got there. It never creates
a Game.

- *Needs from RA:* completion progress (counts and awards in one paged list); optionally
  playtime.
- *Needs from Nexorious:*
  - a stored RA key per user that is not a Storefront Connection: a new kind of thing next to
    `user_sync_configs`, with its own page, schedule and health;
  - a Job kind that walks RA records and finds the user's Game for each;
  - a match from an RA record to a Game: clean the title, compare with the IGDB title of the
    user's Games that have a Copy on the mapped Platform. No IGDB search is needed, since both
    sides are already in hand. Questarr does this **[code]**
    ([retroachievements.ts](https://github.com/Doezer/Questarr/blob/3a6263d25a2ad161245f837208333dbc30b7bcf9/server/retroachievements.ts#L4-L10));
  - a rule for which Copy takes the counts when the Game has several on that Platform;
  - a decision on Play status (below).
- *What it reuses:* the two achievement columns and the badge that shows them.
- *Costs and failure modes:*
  - **It does not do what the issue asks.** A user whose emulated games are not in Nexorious
    gets nothing until they add each by hand. The reporter's request is the adding.
  - **A miss is silent.** A title that does not line up enriches nothing, and there is no
    Pending review for the user to fix it in, unless one is built.
  - **RA records with no Game** need an answer: drop, list, or offer to add. Offering to add is
    option A again.
  - **Play status.** An award is the "stronger signal" ADR 0005 asks for. But a finished status
    takes the Game out of its Pools
    ([ADR 0012](../adr/0012-one-owner-for-pools.md)), and no outside source sets one today.
    RA's words also collide with Nexorious's: RA "beaten" is nearest Completed, RA "mastered"
    is nearest Dominated, and Nexorious's Mastered (all side quests) has no RA signal. RomM maps
    mastered or completed → "completed 100%" and beaten → "finished", on existing ROMs only
    **[code]**
    ([sync_retroachievements_progress.py](https://github.com/rommapp/romm/blob/cfb011be111913e8e81c7ef86e10d396f9d75f39/backend/tasks/scheduled/sync_retroachievements_progress.py#L21-L79)).

### C. Hybrids

- **C1. Import first, enrichment later.** A2 brings the Games in once; B keeps counts and
  awards current afterwards. Each half is useful alone. The cost is building both, and B's new
  "enrichment source" concept.
- **C2. A sync that attaches before it adds.** One repeating Job: for each RA record, enrich
  the matching Copy when the user has one on that Platform; otherwise add a Copy. It avoids
  A1's duplicate Copies. It needs a rule `internal/usergame` does not have (attach to a Copy of
  another Storefront), and still has to say what Storefront and Ownership status an added Copy
  gets.
- **C3. Fetch on the user's machine.** `nexctl` (or a script) reads RA with the user's key and
  uploads the result through an existing Import, as CSV or the Nexorious JSON format. The key
  never reaches the server, which also satisfies RA's rule that requests use the user's own
  credentials. Nothing changes server-side beyond more Platforms. It is one-off, has no web UI,
  and carries no achievement counts.
- **C4. Model "played, ownership unknown" first.** Add an Ownership status for it, or stop
  flagging a Copy without one for sources that cannot know. Then A1, A2 and every route in the
  next section stop writing a false "owned". This is a change to the Collection model, wider
  than RA.

## What comparable tools do

| Tool | Creates games from the RA account? | How it matches | RA credential | Source |
|---|---|---|---|---|
| Playnite SuccessStory | No; decorates | ROM hash, then title + console | User's name + Web API key | [RetroAchievements.cs](https://github.com/Lacro59/playnite-successstory-plugin/blob/36a09ba06e1e4875d6f7fc1ce5c832f37681d87f/source/Clients/RetroAchievements.cs#L81-L105) **[code]** |
| PlayniteAchievements | No; decorates | Manual id, hash, then name | User's name + Web API key | [RetroAchievementsScanner.cs](https://github.com/justin-delano/PlayniteAchievements/blob/3aa335410848f621e50088e4c92acd2befd2d0e6/source/Providers/RetroAchievements/RetroAchievementsScanner.cs#L309-L389) **[code]** |
| RomM | No; decorates, and sets status on existing ROMs | `(ra-N)` filename tag, then RAHasher hash | One server-wide key + each user's RA name | [ra_handler.py](https://github.com/rommapp/romm/blob/cfb011be111913e8e81c7ef86e10d396f9d75f39/backend/handler/metadata/ra_handler.py#L208-L340) **[code]** |
| LaunchBox | No; decorates | RAHasher hash | Name + API key | [help article](https://feedback.launchbox-app.com/en/help/articles/8691984-retroachievements-in-launchbox) **[doc]** |
| Batocera EmulationStation | No; decorates local ROMs | Hash against RA's hash library | Name + password | [RetroAchievements.cpp](https://github.com/batocera-linux/batocera-emulationstation/blob/2d5c861d0693ca2cdc25922f82a70d4c21332e4f/es-app/src/RetroAchievements.cpp#L494-L557) **[code]** |
| Questarr | No; decorates | Title + console | User's name + Web API key | [retroachievements.ts](https://github.com/Doezer/Questarr/blob/3a6263d25a2ad161245f837208333dbc30b7bcf9/server/retroachievements.ts#L4-L10) **[code]** |
| tonkatsu_box | **Yes** | RA title + console → IGDB | User's name + Web API key | [ra_import_service.dart](https://github.com/hacan359/tonkatsu_box/blob/182d7b1b9960ccb14ec39b053e989a1cfaf2c748/lib/core/import/sources/ra/ra_import_service.dart#L56-L71) **[code]** |
| GameTrack | **Yes**, by its store listing | Not confirmed | Not confirmed | [App Store listing](https://apps.apple.com/us/app/gametrack/id1136800740) **[reported]** |
| Infinite Backlog | **Yes**, by a release-note snippet | Not confirmed | Not confirmed | Release 1.6.0 post, which refused the fetch **[reported]** |
| ES-DE, GameVault, Gaseous | No RA account feature | | | ES-DE [ROADMAP.md](https://gitlab.com/es-de/emulationstation-de/-/blob/f2359702596b5e1ca9000e26c978b2049df983d2/ROADMAP.md#L9); repo searches **[code]** |
| RetroArch, RetroDECK | Emulator-level sign-in only | | Name + password | [cheevos.c](https://github.com/libretro/RetroArch/blob/625b09da51b3ccbacfdb4d39d440d02bd0766f2a/cheevos/cheevos.c#L2120-L2203) **[code]** |
| Backloggd, Grouvee, Completionator, HowLongToBeat | Not confirmed either way | | | Nothing official found |

What the table shows:

- **The split follows what the tool holds.** A tool that holds ROM files decorates them and
  matches by hash. A tool that tracks play with no files imports from the account and matches
  by title **[inferred]**. Nexorious holds no files, which puts it with the second group.
- **No Playnite library add-on imports from RA.** Playnite's own extensions repository has no
  RA code, and none of the 62 library manifests in its add-on database mentions it **[code]**.
- **tonkatsu_box is the closest prior art** to option A2: completion progress paged at 500,
  awards for status and date, unmatched games to a text list, and "status downgrades are
  allowed (RA owns progress)" **[code]**.
- **RomM keeps what it cannot place.** RA games the user played that are not among its ROMs
  stay in a per-user progress blob and create nothing **[code]**
  ([user.py](https://github.com/rommapp/romm/blob/cfb011be111913e8e81c7ef86e10d396f9d75f39/backend/models/user.py#L108-L116)).
- **RomM's requests.** It pages `GetUserCompletionProgress` at 500, then calls
  `GetGameInfoAndUserProgress` per game, at most 4 requests a second and halved on a 429
  **[code]**
  ([retroachievements.py](https://github.com/rommapp/romm/blob/cfb011be111913e8e81c7ef86e10d396f9d75f39/backend/adapters/services/retroachievements.py#L24-L74)).
  Its one server-wide key breaks RA's per-user rule (see [Auth](#auth)).

## Other routes for retro and emulated games

Nexorious is a server and does not see the user's ROM folder. For each route: where the data
comes from, and what it carries.

| Route | Reaches the server by | Title | Platform | Ids | Play data | Source |
|---|---|---|---|---|---|---|
| **RomM API** | Server calls the user's RomM with a client token (`rmm_…`, scoped, per user) | `name`, `fs_name` | Platform `igdb_id` | **`igdb_id`**, `ra_id`, hashes | `status`, `last_played`, `completion`, `rating`, `backlogged`; playtime from `/api/play-sessions` | [rom.py](https://github.com/rommapp/romm/blob/cfb011be111913e8e81c7ef86e10d396f9d75f39/backend/endpoints/responses/rom.py#L259-L461), [client-api-tokens.md](https://github.com/rommapp/docs/blob/c53d0da682aa20c939233f57bc4561d5048e1a11/docs/developers/client-api-tokens.md) **[code]** |
| **Gaseous API** | Only with the user's login cookie; no API key | `Name` | Numeric ids, IGDB-shaped (not confirmed) | IGDB id when its metadata source is IGDB | Favourite; statistics endpoint not read | [GamesController.cs](https://github.com/gaseous-project/gaseous-server/blob/0d16034fa96678821d140b41740d24eba510a74a/gaseous-server/Controllers/V1.1/GamesController.cs#L925-L949) **[code]** |
| **ES-DE `gamelist.xml`** | Upload, one file per system | `name` | The system directory's name, not in the file | None | `playtime` (s), `playcount`, `lastplayed`, `favorite`, `completed` | [INSTALL.md](https://gitlab.com/es-de/emulationstation-de/-/blob/f2359702596b5e1ca9000e26c978b2049df983d2/INSTALL.md#L2205-L2309) **[doc]** |
| **Batocera `gamelist.xml`** | Upload, one file per system | `name` | Directory name | `cheevosId` (RA game id), ScreenScraper id, `md5` | `gametime` (s), `playcount`, `lastplayed`, `favorite` | [MetaData.cpp](https://github.com/batocera-linux/batocera-emulationstation/blob/2d5c861d0693ca2cdc25922f82a70d4c21332e4f/es-app/src/MetaData.cpp#L33-L101) **[code]** |
| **RetroArch `.lpl` + `.lrtl`** | Upload, many files | `label` | `db_name` ("Nintendo - Game Boy.lpl") | `crc32` or serial | In separate per-content logs: `runtime`, `last_played`, `play_count` | [playlist.c](https://github.com/libretro/RetroArch/blob/625b09da51b3ccbacfdb4d39d440d02bd0766f2a/playlist.c#L2646-L2685), [runtime_file.c](https://github.com/libretro/RetroArch/blob/625b09da51b3ccbacfdb4d39d440d02bd0766f2a/runtime_file.c#L1253-L1300) **[code]** |
| **LaunchBox XML** | Upload of `Data\Platforms\*.xml` | `Title` | Free-text platform name | LaunchBox DB id | Play count, play time, last played, favourite (plugin API names; XML tags not confirmed) | [IGame reference](https://contributors.launchbox-app.com/plugins/reference/Unbroken.LaunchBox.Plugins.Data.IGame) **[doc]** |
| **Playnite** | Upload of a third-party add-on's CSV or JSON; no built-in export found | `Name` | Platform with a spec id that Playnite maps to an IGDB platform id | Store id only | `Playtime`, `LastActivity`, completion status, favourite | [Game.cs](https://github.com/JosefNemec/Playnite/blob/868b7cff3ec40f4c176308a332385a7caca425a9/source/PlayniteSDK/Models/Game.cs), [Platforms.yaml](https://github.com/JosefNemec/Playnite/blob/868b7cff3ec40f4c176308a332385a7caca425a9/source/Playnite/Emulation/Platforms.yaml#L1-L5) **[code]** |
| **Steam ROM Manager** | Client tool only (binary `shortcuts.vdf`); no list export | `appname` | None | Local shortcut id | None of its own | [vdf-manager.model.ts](https://github.com/SteamGridDB/steam-rom-manager/blob/a02608984941eea9361afbc4a7b1fe2a162845e8/src/models/vdf-manager.model.ts#L42-L61) **[code]** |
| **ROM folder scan** | Client tool only | Parsed from the file name | The folder the user names | Hashes computed locally | None | [No-Intro naming convention](https://wiki.no-intro.org/index.php?title=Naming_Convention) **[doc]** |

Notes on these:

- **RomM is the strongest route.** It is the only one with an IGDB id per game, so an Import
  could skip title matching the way a Nexorious export does. Its token is made for third-party
  clients and can be limited to `roms.read` and `roms.user.read` **[code]**
  ([constants.py](https://github.com/rommapp/romm/blob/cfb011be111913e8e81c7ef86e10d396f9d75f39/backend/handler/auth/constants.py#L14-L19)).
  - It needs the user's RomM URL, so the server would call an address a user typed. Nexorious
    has a rule for that only for notifications (Blocked destinations).
  - `igdb_id` is nullable, and regional ROMs of one game are separate rows with the same id.
  - A ROM in RomM is a file the user has, which is nearer to a Copy than RA's "played".
  - RomM also exposes `ra_id`, which an RA enrichment could use instead of a title match for
    those users.
- **Gamelists and playlists are per system and local.** ES-DE keeps the system only in the
  directory name, so an upload must be the whole `gamelists/` tree or name the system. System
  names differ between ES forks **[doc]**
  ([USERGUIDE.md](https://gitlab.com/es-de/emulationstation-de/-/blob/f2359702596b5e1ca9000e26c978b2049df983d2/USERGUIDE.md#L403)).
  ES-DE writes no entry for a game with only default values **[doc]**, so an unscraped,
  unplayed ROM is missing. RetroDECK and EmuDeck use ES-DE's format; Batocera its fork's.
- **File names need cleaning too.** No-Intro names carry "(Region)", "(Rev X)", "(Beta)",
  "(Proto)", "(Unl)", move a leading article to the end ("Legend of Zelda, The") and are
  ASCII-only **[doc]**. Redump's naming rules could not be read (its wiki was unreachable).
- **Hash lookup services.**
  - Hasheous (`hasheous.org`) takes an MD5, SHA-1, SHA-256 or CRC with no key and returns the
    game with ids from IGDB, TheGamesDB, RetroAchievements and others **[code]**
    ([LookupController.cs](https://github.com/gaseous-project/hasheous/blob/03950f4e6d14fdd93206cc21f3a63e81f3a9ac0b/hasheous/Controllers/V1.0/LookupController.cs#L25-L69)).
    Its rate limits are not published, and whether the IGDB id comes back as a number or a
    slug was not settled.
  - ScreenScraper needs developer credentials granted on request, for free software only, and
    returns its own ids, not IGDB's **[doc]**
    ([API page](https://www.screenscraper.fr/webapi2.php)).
  - Both need hashes, so both need a tool on the machine with the ROMs.
- **Nexorious's own paths already take the result.**
  - CSV Import with a Mapping accepts title, IGDB id, platform, storefront, status with a
    value map, hours, rating, notes, tags and loved **[code]**
    ([internal/importer/csv.go:19-38](../../internal/importer/csv.go)). The platform column
    must hold Nexorious slugs unless a Preset maps names to them **[code]**
    ([csvmap/config.go:91](../../internal/services/csvmap/config.go)).
  - The Nexorious JSON format takes the same per Copy, keyed by IGDB id
    ([import-export-format.md](../import-export-format.md)).
  - `nexctl import` uploads either; `nexctl game add` and the MCP `game_add` tool add one Game
    at a time **[code]** ([cmd/nexctl/doc.go](../../cmd/nexctl/doc.go),
    [internal/mcptools/scope.go](../../internal/mcptools/scope.go)).
  - So any route above works today if something turns its data into a CSV with Nexorious
    platform slugs. A Preset per format (as for Darkadia or Grouvee) would remove that step.
- **Steam's Web API and non-Steam shortcuts:** Valve's documentation for `GetOwnedGames` does
  not mention shortcuts **[doc]**
  ([IPlayerService](https://partner.steamgames.com/doc/webapi/IPlayerService)). Whether a
  Steam sync ever sees them was not confirmed.

## Comparison

| | A1 Sync as a storefront | A2 Import from the API | B Enrichment only | C1 Import, then enrichment | RomM API |
|---|---|---|---|---|---|
| Creates Games (what the issue asks) | Yes | Yes | **No** | Yes | Yes |
| Repeats | Yes | No | Yes | Second half | Either |
| Keeps achievement counts current | Yes | No | Yes | Yes | No |
| New concepts in Nexorious | A non-store Storefront | An Import source with no file | A non-storefront enrichment source | Both | A Connection to a user's own server |
| Duplicate Copies for games already added | Yes | No (merges by Platform, no Storefront) | No | No | No |
| Ownership claim | Must pick a value | Owned by default | None made | Owned by default | Owned by default (nearer the truth) |
| Matching | IGDB title search | IGDB title search | Title against the user's Games | Both | IGDB id |
| Console → Platform table and more Platforms | Needed | Needed | Needed | Needed | Needed (by IGDB platform id) |
| Who it serves | Any RA user | Any RA user | RA users whose games are already in | Any RA user | RomM users |

## Recommendation

This section is my reading, not a finding.

1. **Treat itch.io and RA as two independent sources.** The issue does not join them, and
   itch.io can go ahead as its note describes.
2. **Do not plan RA as enrichment only.** It is the one option that does not do what the
   reporter asks, and it helps only users who have already typed their retro games in. If
   enrichment is built, build it as the second step of C1.
3. **Do not model RA as a Storefront (A1).** It makes a non-store a Storefront, doubles Copies
   for games the user already added, and forces an Ownership status the source cannot know.
4. **Start with a one-off route that reuses Import (A2, or C3 if the key should stay off the
   server).** It matches the reporter's own fallback, needs no new concept in the Collection
   model, and makes the same ownership compromise tracker imports already make. Its work is
   the console → Platform table, more seeded Platforms, and title cleaning, all of which every
   other option needs too.
5. **Decide the "played, ownership unknown" question (C4) on its own**, before or alongside,
   since it decides how honest any retro route can be. It is a Collection-model decision and
   deserves its own issue.
6. **Ask the reporter what they run before choosing between RA and RomM.** If they keep their
   ROMs in RomM, its API is a better source of an "emulation library" than RA: IGDB ids, real
   files, and status. RA then matters only for achievement counts.

## Open questions

For the maintainer:

1. **(Q1) Shape.** A2, C3, C1, or one of the others? Does it need to repeat?
2. **(Q2) Ownership.** May a retro route write "owned" for a game it only knows was played,
   as tracker imports do, or does that need a new Ownership status or a Copy without one?
3. **(Q3) Platforms.** Seed the consoles RA and the ROM managers use (Master System, Game Gear,
   Saturn, PC Engine, Arcade, …)? Which Storefront may they pair with besides Physical?
4. **(Q4) Play status.** May an RA award set Completed or Dominated on a new Game (an Import
   already can)? On an existing one, ever? Does softcore count?
5. **(Q5) Which list.** Everything loaded (recently played) or only games with progress
   (completion progress)? Should hacks, homebrew, demos, prototypes and subsets be dropped,
   cleaned and matched, or sent to Pending review?
6. **(Q6) Want to Play.** Ignore it, or bring it in as Wishlist entries?
7. **(Q7) Other routes.** Is a RomM Connection, or a Preset for gamelists and playlists, wanted
   independently of RA?
8. **(Q8) V1 or V2.** V2 has playtime in one list but is absent from api-docs. Use it, or V1
   with one call per game for playtime?
9. **(Q9) Library.** go-retroachievements or our own client (see
   [Use a library or write a client?](#use-a-library-or-write-a-client))?

Only the reporter can answer:

1. Are your emulated games already in Nexorious, or is getting them in the point?
2. Do you want this to keep updating, or is a one-off import enough?
3. Do you want achievement counts and awards shown, or only the games and a Play status?
4. What do you use to manage ROMs: RomM, an EmulationStation frontend (ES-DE, Batocera,
   RetroDECK), RetroArch alone, LaunchBox, Playnite?
5. How many games does your RA account list as played, and how many of them are hacks,
   homebrew, demos or subsets? (Paging `API_GetUserRecentlyPlayedGames` and counting title
   prefixes answers it.)
6. Would you expect a game you only played on an emulator to show as owned?
7. How many games does `API_GetUserRecentlyPlayedGames`, paged, return against
   `API_GetUserCompletionProgress`? The difference is the games left out of the latter.
8. Does `/v2/users/{ulid}/player-games` with `X-API-Key` return `playtimeTotalSeconds` for
   your games, and does it match the site?
9. Of your RA games, how many does an IGDB title search with the console's platform find?
10. With an IGDB client: is there a RetroAchievements source in `external_game_sources` at all?

Not verified here:

- whether IGDB's `external_game_sources` or `website_types` has a RetroAchievements row;
- RA's V1 rate limit, and the time zone of `LastPlayed`;
- whether `player_games` holds play from before that table existed;
- how GameTrack and Infinite Backlog match and authenticate, and that Infinite Backlog's
  import exists at all beyond a search snippet;
- whether Backloggd, Grouvee, Completionator or HowLongToBeat use RA;
- LaunchBox's XML element names; the LaunchBox help article was read through a summarising
  fetch, so its wording should be re-read before quoting;
- Hasheous's rate limits and the form of the IGDB id it returns; ScreenScraper's quotas;
- Redump's naming rules and No-Intro's DAT terms;
- whether Steam's `GetOwnedGames` returns non-Steam shortcuts;
- RA's deployed terms page, which refused automated fetches; only its source was read.

## Sources

RetroAchievements:

- RetroAchievements/RAWeb at `96dcf7aa53e5`: `public/API/` (`API_GetUserRecentlyPlayedGames`,
  `API_GetUserCompletionProgress`, `API_GetUserAwards`, `API_GetUserWantToPlayList`,
  `API_GetUserSetRequests`, `API_GetGame`, `API_GetGameExtended`, `API_GetGameList`,
  `API_GetGameHashes`, `API_GetConsoleIDs`), `public/llms.txt`, `public/openapi/v2.json`,
  `app/Helpers/database/`, `app/Platform/Actions/`, `app/Platform/Services/`,
  `app/Connect/Actions/`, `app/Policies/UserGameListEntryPolicy.php`, `app/Api/V2/`,
  `app/Models/Game.php`, `app/Models/System.php`, `config/`, `resources/js/pages/terms.tsx`
- RetroAchievements/api-docs at `bde28a2a2c4f`: `docs/v1/`, `docs/index.md`,
  `docs/getting-started.md`
- RetroAchievements/docs at `378013658b66`: `docs/guidelines/content/`
  (`game-info-and-hub-guidelines.md`, `working-with-the-right-rom.md`, `subsets.md`,
  `games-with-parallel-releases.md`, `achievements-for-rom-hacks.md`,
  `progression-and-win-condition-guidelines.md`), `docs/general/glossary.md`,
  `docs/developer-docs/game-identification.md`
- RetroAchievements/rcheevos at `1376722fa59c`: `include/rc_consoles.h`,
  `src/client/rc_client_load.c`
- RetroAchievements/api-js at `e6393ac2c163`
- joshraphael/go-retroachievements at `339f1cf09c27` (`go.mod`, `client.go`, `user.go`,
  `models/`, `connect.go`)

IGDB:

- [IGDB API docs](https://api-docs.igdb.com/): External Game, External Game Source, Website,
  Website Type, Platform (fetched 2026-12-15)

Other tools:

- rommapp/romm at `cfb011be1119` and rommapp/docs at `c53d0da682aa`
- Lacro59/playnite-successstory-plugin at `36a09ba06e1e`; justin-delano/PlayniteAchievements at
  `3aa335410848`; JosefNemec/PlayniteExtensions at `886468f65724`; JosefNemec/PlayniteAddonDatabase
  at `49c89c0f721f`; JosefNemec/Playnite at `868b7cff3ec4`
- batocera-linux/batocera-emulationstation at `2d5c861d0693`; es-de/emulationstation-de at
  `f2359702596b`; RetroDECK/Wiki at `adc160dd9337`; libretro/RetroArch at `625b09da51b3`;
  libretro/docs at `2ccb1c3311e8`
- gaseous-project/gaseous-server at `0d16034fa966`; gaseous-project/hasheous at `03950f4e6d14`;
  Phalcode/gamevault-backend at `6a1ca7644fa8`; SteamGridDB/steam-rom-manager at `a02608984941`
- hacan359/tonkatsu_box at `182d7b1b9960`; Doezer/Questarr at `3a6263d25a2a`
- LaunchBox help and plugin reference; No-Intro naming convention; ScreenScraper API page;
  Valve's `IPlayerService` documentation; GameTrack's App Store listing

Nexorious (at `5aed78ca`): issue #1877, `GLOSSARY.md`, ADRs 0005, 0012 and 0013,
`internal/storefront`, `internal/services/storefrontadapter`, `internal/services/matching`,
`internal/services/importmodel`, `internal/services/csvmap`, `internal/importer`,
`internal/usergame`, `internal/librarysmells`, `internal/enum`, `internal/db/models`,
`internal/db/migrations`, `internal/worker/tasks/sync.go`, `internal/api/router.go`,
`cmd/nexctl/doc.go`, `docs/sync.md`, `docs/user-guide.md`, `docs/import-export-format.md`.
