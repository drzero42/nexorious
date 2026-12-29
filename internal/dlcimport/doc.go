// Package dlcimport imports the DLC a storefront says the user owns (#2076).
//
// A storefront lists Owned extras: the items bought for a game, expansions,
// costumes and unlock keys alike (GLOSSARY: Owned extra). The sync stores them
// with Store, replacing the storefront's list each time; they are never shown.
// IGDB decides which of them are DLC: the check (CheckWorker, one River job
// per parent game, queued with QueueForParent, QueueForMatch or Parents)
// imports each Owned extra IGDB has as DLC, as its own External game matched
// to that DLC and written to the library. It finds the DLC in two steps:
//
//   - By Store ID (#2125). An extra that carries the ID IGDB keeps for it in
//     its store records (GOG, the Microsoft Store) is looked up by it. When
//     the ID names exactly one game and that game is DLC, the extra is that
//     DLC, whatever game IGDB lists it under.
//   - By title, for every other extra: one without a Store ID, one whose ID
//     names no game, several or a game that is no DLC, and all of them when
//     the lookup fails. The check asks IGDB for the parent's DLC and takes
//     the one DecideDLC matches the extra to. IGDB lists a game's DLC under
//     the original, so for a parent that is a Version the check asks for its
//     original's DLC too; the DLC stays a DLC of the game IGDB lists it
//     under.
//
// An extra neither step finds is left as it is: it is a cosmetic or an unlock
// key, or DLC IGDB does not list, and nothing of it reaches the library or
// review. From the library write on, an imported DLC is what internal/gamedlc
// reads, like one the user added.
//
// The parent's IGDB game, which the title match needs, is the one its
// External game at the storefront is matched to. When the user does not own
// the game there (a disc copy, a free game, another release), it is the IGDB
// game a confident search finds by the parent's name; an extra found by its
// Store ID needs no such search. An Unmatched or skipped parent game has its
// extras checked, by Store ID or by title, only once the user matches it.
//
// It is the only writer of owned_extras (guard_test.go), and writes External
// games through internal/externalgame. It imports neither
// internal/joblifecycle, internal/worker/tasks nor internal/api: the check is
// not Job work, as the metadata fetch is not.
package dlcimport
