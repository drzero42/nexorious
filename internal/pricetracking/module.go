package pricetracking

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/dealregion"
	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
)

var (
	// ErrNotFound: the user has no such game, Listing or Seller.
	ErrNotFound = errors.New("no such game, listing or seller")
	// ErrNotWishlisted: the game is not on the Wishlist.
	ErrNotWishlisted = errors.New("the game is not on the wishlist")
	// ErrNotTracked: the user has no such tracked game.
	ErrNotTracked = errors.New("the game is not tracked")
	// ErrInvalid: a value is out of range; the error that wraps it says which.
	ErrInvalid = errors.New("invalid")
	// ErrNoAnswer: the Seller did not answer.
	ErrNoAnswer = errors.New("the seller did not answer")
)

// sellerPatience is how long a user waits for one Seller, or for IGDB, on
// screen. The wait can be long: a Seller's rate limit is shared by the server.
const sellerPatience = 30 * time.Second

// StoreIDs finds a game's products in IGDB's store records; *igdb.Client is
// the implementation outside tests.
type StoreIDs interface {
	// GameStoreIDs returns the store IDs of a game by IGDB source.
	GameStoreIDs(ctx context.Context, gameID int, sources []int) (map[int][]string, error)
}

// Module is price tracking. Build it with New.
type Module struct {
	db      *bun.DB
	igdb    StoreIDs
	sellers []registered
	now     func() time.Time
	// patience is sellerPatience, but for tests; 0 is no limit.
	patience time.Duration
}

// registered is a Seller with the Client its requests go through.
type registered struct {
	seller.Seller
	facts  seller.Facts
	client *seller.Client
}

// New returns price tracking over sellers, normally seller.All(). newLimiter
// builds the rate limiter kept under a key; the server's own shares it between
// its instances when it is set up to. Sellers that share a rate limit get one.
func New(db *bun.DB, igdb StoreIDs, sellers []seller.Seller, newLimiter func(key string, rps float64, burst int) ratelimit.Limiter) *Module {
	m := &Module{db: db, igdb: igdb, now: func() time.Time { return time.Now().UTC() }, patience: sellerPatience}
	limiters := map[string]ratelimit.Limiter{}
	for _, s := range sellers {
		facts := s.Facts()
		of := cmp.Or(facts.RateOf, facts.Name)
		if limiters[of] == nil {
			limiters[of] = newLimiter("price_"+of, float64(facts.Rate.PerHour)/time.Hour.Seconds(), facts.Rate.Burst)
		}
		m.sellers = append(m.sellers, registered{Seller: s, facts: facts, client: seller.NewClient(facts.Rate, limiters[of], observability.HTTPTransport())})
	}
	return m
}

// withPatience runs ask, which asks a Seller or IGDB, and gives up after the
// module's patience, if it has one. A Seller cut off so is one that didn't answer
// (ErrNoAnswer).
func (m *Module) withPatience(ctx context.Context, ask func(context.Context) error) error {
	if m.patience == 0 {
		return ask(ctx)
	}
	limited, cancel := context.WithTimeout(ctx, m.patience)
	defer cancel()
	return ask(limited)
}

// sellerNamed returns the registered Seller named name.
func (m *Module) sellerNamed(name string) (registered, error) {
	for _, s := range m.sellers {
		if s.facts.Name == name {
			return s, nil
		}
	}
	return registered{}, fmt.Errorf("seller %q: %w", name, ErrNotFound)
}

// askable is sellerNamed for a Seller about to be asked: one that is switched off
// is ErrNotFound too.
func (m *Module) askable(ctx context.Context, name string) (registered, error) {
	off, err := switchedOff(ctx, m.db)
	if err != nil {
		return registered{}, err
	}
	if slices.Contains(off, name) {
		return registered{}, fmt.Errorf("seller %q is switched off: %w", name, ErrNotFound)
	}
	return m.sellerNamed(name)
}

// region returns the user's deal region.
func region(ctx context.Context, db bun.IDB, userID string) (string, error) {
	var code string
	err := db.NewRaw(`SELECT deal_region FROM user_settings WHERE user_id = ?`, userID).Scan(ctx, &code)
	if errors.Is(err, sql.ErrNoRows) {
		return dealregion.Default, nil
	}
	if err != nil {
		return "", fmt.Errorf("load deal region: %w", err)
	}
	return code, nil
}
