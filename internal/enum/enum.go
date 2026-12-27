package enum

import (
	"slices"
	"time"
)

// PlayStatus represents valid play_status values for user_games.
type PlayStatus string

const (
	PlayStatusNotStarted PlayStatus = "not_started"
	PlayStatusInProgress PlayStatus = "in_progress"
	PlayStatusCompleted  PlayStatus = "completed"
	PlayStatusMastered   PlayStatus = "mastered"
	PlayStatusDominated  PlayStatus = "dominated"
	PlayStatusShelved    PlayStatus = "shelved"
	PlayStatusDropped    PlayStatus = "dropped"
	// PlayStatusNotInterested is a game the user owns but never means to play.
	PlayStatusNotInterested PlayStatus = "not_interested"
	PlayStatusReplay        PlayStatus = "replay"
)

var validPlayStatuses = map[PlayStatus]bool{
	PlayStatusNotStarted:    true,
	PlayStatusInProgress:    true,
	PlayStatusCompleted:     true,
	PlayStatusMastered:      true,
	PlayStatusDominated:     true,
	PlayStatusShelved:       true,
	PlayStatusDropped:       true,
	PlayStatusNotInterested: true,
	PlayStatusReplay:        true,
}

// Valid reports whether s is a recognised play status.
func (s PlayStatus) Valid() bool {
	return validPlayStatuses[s]
}

// allPlayStatuses lists every valid play status in display order (the order a
// game progresses through, not alphabetical).
var allPlayStatuses = []PlayStatus{
	PlayStatusNotStarted,
	PlayStatusInProgress,
	PlayStatusCompleted,
	PlayStatusMastered,
	PlayStatusDominated,
	PlayStatusShelved,
	PlayStatusDropped,
	PlayStatusNotInterested,
	PlayStatusReplay,
}

// AllPlayStatuses returns every valid play status as plain strings, in display
// order. These are stable enum values, so clients may rely on them directly.
func AllPlayStatuses() []string {
	return playStatusStrings(allPlayStatuses)
}

// FinishedPlayStatuses are the Finished play statuses: a game that changes to
// one from another status leaves every pool, and a game with one is excluded
// from pool suggestions (#955). dropped is included deliberately:
// it is the strongest "not next" signal, so it leaves the plan like a completion.
// not_interested is included for the same reason: the user never means to
// play the game (#2020).
var FinishedPlayStatuses = []PlayStatus{
	PlayStatusCompleted,
	PlayStatusMastered,
	PlayStatusDominated,
	PlayStatusDropped,
	PlayStatusNotInterested,
}

// Finished reports whether s is in FinishedPlayStatuses.
func (s PlayStatus) Finished() bool {
	return slices.Contains(FinishedPlayStatuses, s)
}

// FinishedPlayStatusStrings returns the finished set as plain strings, for use
// in SQL `IN (?)` clauses via bun.List.
func FinishedPlayStatusStrings() []string {
	return playStatusStrings(FinishedPlayStatuses)
}

// playStatusStrings converts play statuses to plain strings, keeping their order.
func playStatusStrings(statuses []PlayStatus) []string {
	out := make([]string, len(statuses))
	for i, s := range statuses {
		out[i] = string(s)
	}
	return out
}

// BeatenPlayStatuses are the Finished play statuses the user played through:
// every Finished status except dropped and not_interested (see GLOSSARY
// "Beaten").
var BeatenPlayStatuses = []PlayStatus{
	PlayStatusCompleted,
	PlayStatusMastered,
	PlayStatusDominated,
}

// BeatenPlayStatusStrings returns the beaten set as plain strings, for use in
// SQL `IN (?)` clauses via bun.List.
func BeatenPlayStatusStrings() []string {
	return playStatusStrings(BeatenPlayStatuses)
}

// OwnershipStatus represents valid ownership_status values for
// user_game_platforms and external_games. The *_ownership_status_check
// constraints on both tables list every value: a new one needs a migration that
// widens them.
type OwnershipStatus string

const (
	OwnershipOwned         OwnershipStatus = "owned"
	OwnershipBorrowed      OwnershipStatus = "borrowed"
	OwnershipRented        OwnershipStatus = "rented"
	OwnershipSubscription  OwnershipStatus = "subscription"
	OwnershipNoLongerOwned OwnershipStatus = "no_longer_owned"
)

var validOwnershipStatuses = map[OwnershipStatus]bool{
	OwnershipOwned:         true,
	OwnershipBorrowed:      true,
	OwnershipRented:        true,
	OwnershipSubscription:  true,
	OwnershipNoLongerOwned: true,
}

// Valid reports whether s is a recognised ownership status.
func (s OwnershipStatus) Valid() bool {
	return validOwnershipStatuses[s]
}

// Rank returns how strong an ownership status is; higher is stronger. Owned
// ranks above borrowed and rented (equal), then subscription, then
// no_longer_owned; an unknown or empty status ranks 0.
func (s OwnershipStatus) Rank() int {
	switch s {
	case OwnershipOwned:
		return 4
	case OwnershipBorrowed, OwnershipRented:
		return 3
	case OwnershipSubscription:
		return 2
	case OwnershipNoLongerOwned:
		return 1
	default:
		return 0
	}
}

// allOwnershipStatuses lists every valid ownership status in display order.
var allOwnershipStatuses = []OwnershipStatus{
	OwnershipOwned,
	OwnershipBorrowed,
	OwnershipRented,
	OwnershipSubscription,
	OwnershipNoLongerOwned,
}

// AllOwnershipStatuses returns every valid ownership status as plain strings,
// in display order. These are stable enum values, so clients may rely on them
// directly.
func AllOwnershipStatuses() []string {
	out := make([]string, len(allOwnershipStatuses))
	for i, s := range allOwnershipStatuses {
		out[i] = string(s)
	}
	return out
}

// SyncFrequency represents valid user_sync_configs.frequency values: how often
// the scheduler starts a store's sync. Manual means never on a schedule. The
// API refuses any other value; the column has no check constraint.
type SyncFrequency string

const (
	SyncManual SyncFrequency = "manual"
	SyncHourly SyncFrequency = "hourly"
	SyncDaily  SyncFrequency = "daily"
	SyncWeekly SyncFrequency = "weekly"
)

// syncIntervals is the time between scheduled syncs of each frequency but
// manual.
var syncIntervals = map[SyncFrequency]time.Duration{
	SyncHourly: time.Hour,
	SyncDaily:  24 * time.Hour,
	SyncWeekly: 7 * 24 * time.Hour,
}

// allSyncFrequencies lists every valid sync frequency, from never on a
// schedule to the longest interval.
var allSyncFrequencies = []SyncFrequency{SyncManual, SyncHourly, SyncDaily, SyncWeekly}

// Valid reports whether f is a recognised sync frequency.
func (f SyncFrequency) Valid() bool {
	return slices.Contains(allSyncFrequencies, f)
}

// AllSyncFrequencies returns every valid sync frequency as plain strings. These
// are stable enum values, so clients may rely on them directly.
func AllSyncFrequencies() []string {
	out := make([]string, len(allSyncFrequencies))
	for i, f := range allSyncFrequencies {
		out[i] = string(f)
	}
	return out
}

// Interval returns the time between scheduled syncs, and false for manual or
// an unknown frequency.
func (f SyncFrequency) Interval() (time.Duration, bool) {
	d, ok := syncIntervals[f]
	return d, ok
}

// ChangeType represents valid change_type values for the changes table, a
// Job's Diff (internal/jobdiff): the list a row, and a line, is in.
type ChangeType string

const (
	ChangeAdded            ChangeType = "added"
	ChangeUpdated          ChangeType = "updated"
	ChangeRemoved          ChangeType = "removed"
	ChangeStatusChanged    ChangeType = "status_changed"
	ChangeSkipped          ChangeType = "skipped"
	ChangeAlreadyInLibrary ChangeType = "already_in_library"
)

// DLCGameTypes are the IGDB game types that count as DLC (#2017): DLC (1)
// and Expansion (2). IGDB links each of them to its game with parent_game.
// Other types with a parent are not DLC: Episodes (6) are how the game itself
// was released and count as games, Packs / Addons (13) are cosmetic, and
// Ports (11), Mods (5) and Seasons (7) are not add-ons.
var DLCGameTypes = []int16{1, 2}

// IsDLCGameType reports whether the IGDB game type t counts as DLC.
func IsDLCGameType(t int16) bool {
	return slices.Contains(DLCGameTypes, t)
}

// AddOnGameTypes are the IGDB game types that add to or change another game:
// DLC (1), Expansion (2), Mod (5), Pack / Addon (13) and Update (14). The
// Games choice of the IGDB search leaves them out (#2097). Bundles (3) are
// not among them: a sync item can be a bundle.
var AddOnGameTypes = []int16{1, 2, 5, 13, 14}

// IGDBSearchShow is which IGDB entries an IGDB search shows (#2097).
type IGDBSearchShow string

const (
	// IGDBSearchShowAll shows every entry.
	IGDBSearchShowAll IGDBSearchShow = "all"
	// IGDBSearchShowGames leaves out AddOnGameTypes; an entry with no game
	// type is shown, as IGDB leaves it empty on many real games.
	IGDBSearchShowGames IGDBSearchShow = "games"
	// IGDBSearchShowDLC shows only DLCGameTypes.
	IGDBSearchShowDLC IGDBSearchShow = "dlc"
)

// Valid reports whether s is a recognised IGDB search choice.
func (s IGDBSearchShow) Valid() bool {
	switch s {
	case IGDBSearchShowAll, IGDBSearchShowGames, IGDBSearchShowDLC:
		return true
	}
	return false
}

// BundleGameType is IGDB's game type of a bundle of games (3). Matching keeps
// bundles as candidates, since a store item can be one, but prefers a game
// that ties with a bundle (matching.Decide).
const BundleGameType int16 = 3

// IsBundleGameType reports whether the IGDB game type t, if known, is a
// bundle.
func IsBundleGameType(t *int16) bool {
	return t != nil && *t == BundleGameType
}

// EpisodeGameType is IGDB's game type of an Episode (6): a part the game was
// released in, linked with parent_game to the season it belongs to. A loose
// storefront's Store ID that names an Episode counts as naming its season
// (#2122).
const EpisodeGameType int16 = 6

// RemakeGameTypes are the IGDB game types of a remake (8) or remaster (9)
// (#2018). IGDB links each to the game it remakes with parent_game, but it is
// a game of its own, never a version of that game.
var RemakeGameTypes = []int16{8, 9}

// IsRemakeGameType reports whether the IGDB game type t is a remake or
// remaster.
func IsRemakeGameType(t int16) bool {
	return slices.Contains(RemakeGameTypes, t)
}

// versionParentGameTypes are the IGDB game types whose parent_game is a game
// they are a version of: Expanded Game (10), Port (11) and Update (14).
var versionParentGameTypes = []int16{10, 11, 14}

// NextVersionStep returns the game one step nearer the original of a game of
// IGDB type gameType with the given version_parent and parent_game (#2018):
// its version_parent, or else its parent_game when its type makes it a
// version of that game. A remake, a remaster and DLC are never a version of
// another game, so the steps stop at them; ok is false when there is no step.
func NextVersionStep(gameType *int16, versionParent, parentGame *int) (next int, ok bool) {
	if gameType != nil && (IsRemakeGameType(*gameType) || IsDLCGameType(*gameType)) {
		return 0, false
	}
	if versionParent != nil {
		return *versionParent, true
	}
	if parentGame != nil && gameType != nil && slices.Contains(versionParentGameTypes, *gameType) {
		return *parentGame, true
	}
	return 0, false
}

// ListingState is what a Seller says about a Listing's product in the user's
// deal region (GLOSSARY: Listing). It is not a failure to look the price up.
type ListingState string

const (
	// ListingPriced can be bought now.
	ListingPriced ListingState = "priced"
	// ListingFree costs nothing now.
	ListingFree ListingState = "free"
	// ListingNotInRegion is not sold in the deal region, or a Seller can't
	// tell that from ListingGone.
	ListingNotInRegion ListingState = "not_in_region"
	// ListingNotReleased is not out yet; it may have a pre-order price.
	ListingNotReleased ListingState = "not_released"
	// ListingGone can no longer be bought from the Seller in any region, or
	// is unknown to it.
	ListingGone ListingState = "gone"
)
