package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	battlenetsvc "github.com/drzero42/nexorious/internal/services/battlenet"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const battleNet = "battle-net"

// BattleNetPageError is a handed-over text that is not its page's list: a
// sign-in page, a cut-off text or the other page. Page names which.
type BattleNetPageError = battlenetsvc.PageError

// The two pages of a Battle.net hand-over.
const (
	BattleNetGamesAndSubs = battlenetsvc.GamesAndSubs
	BattleNetClassicGames = battlenetsvc.ClassicGames
)

// ErrBattleNetNothingHandedOver: both handed-over texts are empty.
var ErrBattleNetNothingHandedOver = battlenetsvc.ErrNothingHandedOver

// ErrHandedOver is a sync asked of a storefront that has no Connection: its
// sync starts only when a library is handed over.
var ErrHandedOver = errors.New("storefront: syncs only from a handed-over library")

// ErrNoHandedOverLibrary is a sync of such a storefront that finds no library
// waiting for it.
var ErrNoHandedOverLibrary = errors.New("no library was handed over for this sync")

// HandOverBattleNet reads the bodies of Battle.net's games-and-subs and
// classic-games pages as the user's browser handed them over, and stores the
// games as the library the next Battle.net sync reads, replacing one that
// still waits. Only the games' ids and titles are stored: the CD keys, and
// everything else of the texts, are dropped here. Either text may be empty;
// the sync then marks nothing removed. It returns a *BattleNetPageError for a
// text that is not its page's list and ErrBattleNetNothingHandedOver when
// both are empty, storing nothing.
func (c *Connections) HandOverBattleNet(ctx context.Context, userID, gamesAndSubs, classicGames string) error {
	lib, err := battlenetsvc.Parse(gamesAndSubs, classicGames)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(lib)
	if err != nil {
		return fmt.Errorf("hand over battle.net library: marshal: %w", err)
	}
	now := time.Now().UTC()
	row := &models.UserSyncConfig{
		ID: uuid.NewString(), UserID: userID, Storefront: battleNet,
		Frequency: enum.SyncManual, HandedOverLibrary: raw,
		CreatedAt: now, UpdatedAt: now,
	}
	if _, err := c.db.NewInsert().Model(row).
		On("CONFLICT (user_id, storefront) DO UPDATE SET handed_over_library = EXCLUDED.handed_over_library, updated_at = EXCLUDED.updated_at").
		Exec(ctx); err != nil {
		return fmt.Errorf("hand over battle.net library: %w", err)
	}
	return nil
}

// battleNetAdapter builds the library adapter from a handed-over library.
func battleNetAdapter(raw json.RawMessage) (storefrontadapter.Adapter, error) {
	var lib battlenetsvc.Library
	if err := json.Unmarshal(raw, &lib); err != nil {
		return nil, fmt.Errorf("battle.net: the handed-over library does not decode: %w", err)
	}
	return battlenetsvc.NewAdapter(lib), nil
}
