package pricetracking

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/services/matching"
)

// Outcome is what looking for a game's products at a Seller came to. Empty:
// the Seller was not asked, as its Storefront is not one of the defaults.
type Outcome string

const (
	// OutcomeFound: the Seller has products of the game. Without a Listing
	// there, the user is to choose one.
	OutcomeFound Outcome = "found"
	// OutcomeNotFound: neither IGDB nor the Seller's search has one.
	OutcomeNotFound Outcome = "not_found"
	// OutcomeUnanswered: the Seller, or IGDB, didn't answer.
	OutcomeUnanswered Outcome = "unanswered"
)

// Tracking is a tracked game's Price target and Listings.
type Tracking struct {
	UserGameID  string
	MinDiscount int
	// Sellers has every registered Seller, in the registry's order.
	Sellers []SellerTracking
}

// SellerTracking is one Seller's part of a Tracking.
type SellerTracking struct {
	Seller     string
	Storefront string
	Outcome    Outcome
	Listings   []Listing
}

// Listing is one product a tracked game's price is followed on.
type Listing struct {
	ID        string
	ProductID string
	Title     string
	URL       string
	// State is empty, and CheckedAt nil, until the price is looked up in the
	// user's deal region.
	State     enum.ListingState
	Price     *seller.Price
	Discount  int
	OnTarget  bool
	CheckedAt *time.Time
	// MaxPrice is the user's maximum price, nil for none. MaxPriceIgnored: it
	// is in another currency than the price, and the user is to set a new one.
	MaxPrice         *int64
	MaxPriceCurrency string
	MaxPriceIgnored  bool
}

type listingRow struct {
	ID               string             `bun:"id"`
	UserGameID       string             `bun:"user_game_id"`
	Seller           string             `bun:"seller"`
	ProductID        string             `bun:"product_id"`
	Title            string             `bun:"title"`
	URL              string             `bun:"url"`
	State            *enum.ListingState `bun:"state"`
	Price            *int64             `bun:"price"`
	Regular          *int64             `bun:"regular_price"`
	Currency         *string            `bun:"currency"`
	CheckedAt        *time.Time         `bun:"checked_at"`
	MaxPrice         *int64             `bun:"max_price"`
	MaxPriceCurrency *string            `bun:"max_price_currency"`
	NotifiedPrice    *int64             `bun:"notified_price"`
	PendingNotice    *NoticeKind        `bun:"pending_notice"`
}

const listingColumns = `l.id, l.user_game_id, l.seller, l.product_id, l.title, l.url, l.state, l.price, l.regular_price,
	l.currency, l.checked_at, l.max_price, l.max_price_currency, l.notified_price, l.pending_notice`

func (l *listingRow) price() *seller.Price { return priceOf(l.Price, l.Regular, l.Currency) }

func (l *listingRow) listing(minDiscount int) Listing {
	out := Listing{
		ID: l.ID, ProductID: l.ProductID, Title: l.Title, URL: l.URL, Price: l.price(), CheckedAt: l.CheckedAt,
		OnTarget: l.onTarget(minDiscount), MaxPrice: l.MaxPrice, MaxPriceIgnored: l.maxPriceIgnored(),
	}
	out.Discount = Discount(out.Price)
	if l.State != nil {
		out.State = *l.State
	}
	if l.MaxPriceCurrency != nil {
		out.MaxPriceCurrency = *l.MaxPriceCurrency
	}
	return out
}

// Track starts tracking a wishlisted game with the user's defaults. At each
// default Storefront, the one product IGDB names that can be bought becomes a
// Listing; otherwise the Outcome says whether there is anything to choose
// from. A game that is already tracked is left as it is.
//
// A Seller that doesn't answer fails neither the others nor Track.
func (m *Module) Track(ctx context.Context, userID, userGameID string) (Tracking, error) {
	game, err := wishlisted(ctx, m.db, userID, userGameID, false)
	if err != nil {
		return Tracking{}, err
	}
	if tr, err := m.Get(ctx, userID, userGameID); !errors.Is(err, ErrNotTracked) {
		return tr, err
	}
	defaults, err := m.Defaults(ctx, userID)
	if err != nil {
		return Tracking{}, err
	}
	reg, err := region(ctx, m.db, userID)
	if err != nil {
		return Tracking{}, err
	}
	known, igdbAnswered := m.igdbProducts(ctx, game.GameID)

	finds := make([]find, len(m.sellers))
	for i, s := range m.sellers {
		finds[i].igdbProducts = known[s.facts.IGDBSource]
		if !slices.Contains(defaults.Storefronts, s.facts.Storefront) {
			continue
		}
		f, err := m.find(ctx, s, game.Title, finds[i].igdbProducts, reg)
		if ctx.Err() != nil {
			return Tracking{}, ctx.Err()
		}
		if err != nil && !errors.Is(err, ErrNoAnswer) {
			return Tracking{}, err
		}
		if err != nil {
			slog.WarnContext(ctx, "price tracking: seller did not answer", logging.KeySource, s.facts.Name, logging.KeyErr, err,
				logging.Cat(logging.CategoryExternalAPI))
			f.outcome = OutcomeUnanswered
		} else if f.outcome == OutcomeNotFound && !igdbAnswered {
			f.outcome = OutcomeUnanswered
		}
		finds[i] = f
	}

	err = m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := wishlisted(ctx, tx, userID, userGameID, true); err != nil {
			return err
		}
		res, err := tx.NewRaw(
			`INSERT INTO price_targets (user_game_id, min_discount) VALUES (?, ?) ON CONFLICT (user_game_id) DO NOTHING`,
			userGameID, defaults.MinDiscount,
		).Exec(ctx)
		if err != nil {
			return fmt.Errorf("insert price target: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err // a second Track got there first
		}
		now, err := region(ctx, tx, userID)
		if err != nil {
			return err
		}
		for i, s := range m.sellers {
			f := finds[i]
			if _, err := tx.NewRaw(
				`INSERT INTO price_target_sellers (user_game_id, seller, igdb_product_ids, outcome) VALUES (?, ?, ?, NULLIF(?, ''))`,
				userGameID, s.facts.Name, pgdialect.Array(append([]string{}, f.igdbProducts...)), f.outcome,
			).Exec(ctx); err != nil {
				return fmt.Errorf("insert price target seller: %w", err)
			}
			if f.listing == nil {
				continue
			}
			if err := insertListing(ctx, tx, userGameID, s.facts.Name, *f.listing, defaults.MinDiscount, now == reg); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Tracking{}, err
	}
	return m.Get(ctx, userID, userGameID)
}

// find is what was found of a game at one Seller.
type find struct {
	igdbProducts []string
	outcome      Outcome
	// listing is the product to list without asking.
	listing *quote
}

// find looks for the products of the game title at s.
func (m *Module) find(ctx context.Context, s registered, title string, igdbProducts []string, region string) (find, error) {
	f := find{igdbProducts: igdbProducts}
	quotes, err := m.quotes(ctx, s, igdbProducts, region, nil)
	if err != nil {
		return f, err
	}
	var remaining []quote
	for _, id := range igdbProducts {
		if q, ok := quotes[id]; ok && q.State != enum.ListingGone {
			remaining = append(remaining, q)
		}
	}
	if len(remaining) > 0 {
		f.outcome = OutcomeFound
		if len(remaining) == 1 {
			f.listing = &remaining[0]
		}
		return f, nil
	}
	found, err := m.search(ctx, s, title, region)
	if err != nil {
		return f, err
	}
	f.outcome = OutcomeNotFound
	for _, q := range found {
		if q.State != enum.ListingGone && titleMatches(q.Title, title) {
			f.outcome = OutcomeFound
		}
	}
	return f, nil
}

// igdbProducts returns the products IGDB names for a game, by source, and
// whether it answered. An IGDB that is not configured names none.
func (m *Module) igdbProducts(ctx context.Context, gameID int) (map[int][]string, bool) {
	var sources []int
	for _, s := range m.sellers {
		if s.facts.IGDBSource != 0 {
			sources = append(sources, s.facts.IGDBSource)
		}
	}
	ids, err := m.igdb.GameStoreIDs(ctx, gameID, sources)
	if errors.Is(err, igdb.ErrIGDBNotConfigured) {
		return nil, true
	}
	if err != nil {
		slog.WarnContext(ctx, "price tracking: look up the game's products in IGDB", logging.KeyErr, err,
			logging.Cat(logging.CategoryExternalAPI))
		return nil, false
	}
	return ids, true
}

// titleMatches reports whether a product's title is, or starts with, the
// game's title, ignoring case and punctuation.
func titleMatches(product, game string) bool {
	p, g := plainTitle(product), plainTitle(game)
	return g != "" && (p == g || strings.HasPrefix(p, g+" "))
}

// reInitial matches a letter with a dot that is a word of its own, as in
// "S.T.A.L.K.E.R.", which is also written STALKER.
var reInitial = regexp.MustCompile(`\b(\pL)\.`)

func plainTitle(title string) string {
	title = reInitial.ReplaceAllString(title, "$1")
	return strings.Join(strings.FieldsFunc(matching.NormalizeTitle(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

type wishlistedGame struct {
	GameID     int    `bun:"game_id"`
	Title      string `bun:"title"`
	Wishlisted bool   `bun:"is_wishlisted"`
}

// wishlisted loads the user's wishlisted game. With lock it stays wishlisted
// until the transaction ends.
func wishlisted(ctx context.Context, db bun.IDB, userID, userGameID string, lock bool) (wishlistedGame, error) {
	query := `SELECT ug.game_id, g.title, ug.is_wishlisted FROM user_games ug JOIN games g ON g.id = ug.game_id
		WHERE ug.id = ? AND ug.user_id = ?`
	if lock {
		query += ` FOR UPDATE OF ug`
	}
	var game wishlistedGame
	err := db.NewRaw(query, userGameID, userID).Scan(ctx, &game)
	if errors.Is(err, sql.ErrNoRows) {
		return game, ErrNotFound
	}
	if err != nil {
		return game, fmt.Errorf("load wishlisted game: %w", err)
	}
	if !game.Wishlisted {
		return game, ErrNotWishlisted
	}
	return game, nil
}

// insertListing lists the product q. When it is not of the user's region any
// more, as that changed meanwhile, the listing waits for its first price.
func insertListing(ctx context.Context, tx bun.Tx, userGameID, sellerName string, q quote, minDiscount int, inRegion bool) error {
	l := listingRow{ID: uuid.NewString(), UserGameID: userGameID, Seller: sellerName, ProductID: q.ID, Title: q.Title, URL: q.URL}
	if inRegion {
		l.see(q, minDiscount, true)
	}
	if _, err := tx.NewRaw(
		`INSERT INTO price_listings (id, user_game_id, seller, product_id, title, url, state, price, regular_price, currency, checked_at, notified_price)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (user_game_id, seller, product_id) DO NOTHING`,
		l.ID, l.UserGameID, l.Seller, l.ProductID, l.Title, l.URL, l.State, l.Price, l.Regular, l.Currency, l.CheckedAt, l.NotifiedPrice,
	).Exec(ctx); err != nil {
		return fmt.Errorf("insert listing: %w", err)
	}
	return nil
}

// Get returns a tracked game's Price target and Listings. It asks no Seller.
func (m *Module) Get(ctx context.Context, userID, userGameID string) (Tracking, error) {
	tr := Tracking{UserGameID: userGameID}
	var err error
	if tr.MinDiscount, err = minDiscount(ctx, m.db, userID, userGameID, false); err != nil {
		return Tracking{}, err
	}
	var outcomes []struct {
		Seller  string  `bun:"seller"`
		Outcome Outcome `bun:"outcome"`
	}
	if err := m.db.NewRaw(
		`SELECT seller, COALESCE(outcome, '') AS outcome FROM price_target_sellers WHERE user_game_id = ?`, userGameID,
	).Scan(ctx, &outcomes); err != nil {
		return Tracking{}, fmt.Errorf("load price target sellers: %w", err)
	}
	var rows []listingRow
	if err := m.db.NewRaw(
		`SELECT `+listingColumns+` FROM price_listings l WHERE l.user_game_id = ? ORDER BY l.created_at, l.id`, userGameID,
	).Scan(ctx, &rows); err != nil {
		return Tracking{}, fmt.Errorf("load listings: %w", err)
	}
	for _, s := range m.sellers {
		st := SellerTracking{Seller: s.facts.Name, Storefront: s.facts.Storefront}
		for _, o := range outcomes {
			if o.Seller == st.Seller {
				st.Outcome = o.Outcome
			}
		}
		for _, l := range rows {
			if l.Seller == st.Seller {
				st.Listings = append(st.Listings, l.listing(tr.MinDiscount))
			}
		}
		tr.Sellers = append(tr.Sellers, st)
	}
	return tr, nil
}

// minDiscount returns the minimum discount of the user's tracked game, or
// ErrNotTracked. With lock the target stays as it is until the transaction
// ends.
func minDiscount(ctx context.Context, db bun.IDB, userID, userGameID string, lock bool) (int, error) {
	query := `SELECT t.min_discount FROM price_targets t JOIN user_games ug ON ug.id = t.user_game_id
		WHERE t.user_game_id = ? AND ug.user_id = ?`
	if lock {
		query += ` FOR UPDATE OF t`
	}
	var percent int
	err := db.NewRaw(query, userGameID, userID).Scan(ctx, &percent)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotTracked
	}
	if err != nil {
		return 0, fmt.Errorf("load price target: %w", err)
	}
	return percent, nil
}

// Stop ends the tracking of the user's game, dropping its Listings and Price
// target.
func (m *Module) Stop(ctx context.Context, userID, userGameID string) error {
	return m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := minDiscount(ctx, tx, userID, userGameID, true); err != nil {
			return err
		}
		return EndTracking(ctx, tx, userGameID)
	})
}

// EndTracking ends the tracking of games that leave the Wishlist, in the
// caller's transaction. Games that are not tracked are left alone.
func EndTracking(ctx context.Context, db bun.IDB, userGameIDs ...string) error {
	if len(userGameIDs) == 0 {
		return nil
	}
	if _, err := db.NewRaw(`DELETE FROM price_targets WHERE user_game_id IN (?)`, bun.List(userGameIDs)).Exec(ctx); err != nil {
		return fmt.Errorf("end price tracking: %w", err)
	}
	return nil
}
