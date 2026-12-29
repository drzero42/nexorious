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
// the Seller was not asked, as the game is not wanted from its Storefront or it
// sells nothing for the wanted Platforms.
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

// Valid reports whether o is one of the Outcomes, the empty one included.
func (o Outcome) Valid() bool {
	switch o {
	case "", OutcomeFound, OutcomeNotFound, OutcomeUnanswered:
		return true
	}
	return false
}

// Tracking is a tracked game's Price target and Listings.
type Tracking struct {
	UserGameID  string
	MinDiscount int
	// Sellers has every Seller that isn't switched off, in the registry's order.
	Sellers []SellerTracking
}

// SellerTracking is one Seller's part of a Tracking.
type SellerTracking struct {
	Seller string
	// SellerName is what the user knows the Seller by.
	SellerName string
	Storefront string
	Outcome    Outcome
	// NeverAsked: the game is wanted from its Storefront and for a Platform it
	// sells for, but was never looked for there, as the Seller was added since.
	NeverAsked bool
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
	Platforms        []string           `bun:"platforms,array"`
	CheckedAt        *time.Time         `bun:"checked_at"`
	MaxPrice         *int64             `bun:"max_price"`
	MaxPriceCurrency *string            `bun:"max_price_currency"`
	NotifiedPrice    *int64             `bun:"notified_price"`
	PendingNotice    *NoticeKind        `bun:"pending_notice"`
}

const listingColumns = `l.id, l.user_game_id, l.seller, l.product_id, l.title, l.url, l.state, l.price, l.regular_price,
	l.currency, l.platforms, l.checked_at, l.max_price, l.max_price_currency, l.notified_price, l.pending_notice`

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

// Track starts tracking a wishlisted game with the user's defaults, for the
// Platforms and from the Storefronts it is wanted on. At each Storefront that
// sells for one of them, the one product IGDB names for a Platform that can be
// bought becomes a Listing. Where IGDB doesn't have the Seller's product IDs, or
// answers that it knows none for the game, it is the only product with a matching
// title, if that is just the game's title and it is sold in the user's deal
// region. Otherwise the Outcome says whether there is anything to choose from.
// dlc.go says which products count for a DLC and for any other game. A game that
// is already tracked is left as it is.
//
// A Seller that doesn't answer fails neither the others nor Track.
func (m *Module) Track(ctx context.Context, userID, userGameID string) (Tracking, error) {
	if err := untilSettled(func() error { return m.track(ctx, userID, userGameID, false) }); err != nil {
		return Tracking{}, err
	}
	return m.Get(ctx, userID, userGameID)
}

// track is Track. tell: leave what is on target for TakeStarted.
func (m *Module) track(ctx context.Context, userID, userGameID string, tell bool) error {
	game, err := wishlisted(ctx, m.db, userID, userGameID, false)
	if err != nil {
		return err
	}
	if _, err := loadTarget(ctx, m.db, userID, userGameID, false); !errors.Is(err, ErrNotTracked) {
		return err
	}
	defaults, err := m.Defaults(ctx, userID)
	if err != nil {
		return err
	}
	wants := target{MinDiscount: defaults.MinDiscount}
	choices := []choice{platformsWanted, storefrontsWanted}
	chosen := make([][]string, len(choices))
	for i, c := range choices {
		if chosen[i], err = c.load(ctx, m.db, userGameID); err != nil {
			return err
		}
		*c.of(&wants) = chosen[i]
		if len(chosen[i]) == 0 {
			*c.of(&wants) = c.ofDefaults(defaults)
		}
	}
	reg, err := region(ctx, m.db, userID)
	if err != nil {
		return err
	}
	lookFor := make([][]string, len(m.sellers))
	for i, s := range m.sellers {
		if wants.asks(s) {
			lookFor[i] = wants.Platforms
		}
	}
	finds, err := m.findAll(ctx, game, wants.Platforms, lookFor, nil, reg)
	if err != nil {
		return err
	}

	return m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := wishlisted(ctx, tx, userID, userGameID, true); err != nil {
			return err
		}
		for i, c := range choices {
			if still, err := c.load(ctx, tx, userGameID); err != nil {
				return err
			} else if !slices.Equal(still, chosen[i]) {
				return errOvertaken
			}
		}
		// Locked above: a second Track that got there first is seen here.
		if _, err := loadTarget(ctx, tx, userID, userGameID, false); !errors.Is(err, ErrNotTracked) {
			return err
		}
		if err := insertTarget(ctx, tx, userGameID, wants); err != nil {
			return err
		}
		now, err := region(ctx, tx, userID)
		if err != nil {
			return err
		}
		if tell && now != reg {
			return errOvertaken // a check of the new region has not seen this game
		}
		for i, s := range m.sellers {
			if err := finds[i].save(ctx, tx, userGameID, s.facts.Name, wants.MinDiscount, now == reg, tell); err != nil {
				return err
			}
		}
		return nil
	})
}

// find is what was found of a game at one Seller.
type find struct {
	igdbProducts []string
	outcome      Outcome
	// listings are the products to list without asking.
	listings []quote
}

// save stores what was found for a tracked game. inRegion: the prices are of
// the user's deal region. tell: leave those on target for TakeStarted.
func (f find) save(ctx context.Context, tx bun.Tx, userGameID, sellerName string, minDiscount int, inRegion, tell bool) error {
	if _, err := tx.NewRaw(
		`INSERT INTO price_target_sellers (user_game_id, seller, igdb_product_ids, outcome) VALUES (?, ?, ?, NULLIF(?, ''))
		 ON CONFLICT (user_game_id, seller) DO UPDATE SET igdb_product_ids = EXCLUDED.igdb_product_ids, outcome = EXCLUDED.outcome`,
		userGameID, sellerName, pgdialect.Array(append([]string{}, f.igdbProducts...)), f.outcome,
	).Exec(ctx); err != nil {
		return fmt.Errorf("store price target seller: %w", err)
	}
	for _, q := range f.listings {
		if err := insertListing(ctx, tx, userGameID, sellerName, q, minDiscount, inRegion, tell); err != nil {
			return err
		}
	}
	return nil
}

// findAll looks for a game's products at each Seller, in their order, on the
// Platforms in lookFor that it sells for; one with none of them isn't asked.
// wanted are all Platforms the game is wanted on.
// stored are the products known by the Seller's name, for where IGDB names
// none now. A Seller that is switched off isn't asked.
func (m *Module) findAll(ctx context.Context, game wishlistedGame, wanted []string, lookFor [][]string, stored map[string][]string, region string) ([]find, error) {
	finds := make([]find, len(m.sellers))
	off, err := switchedOff(ctx, m.db)
	if err != nil {
		return nil, err
	}
	asking := false
	for i, s := range m.sellers {
		lookFor[i] = slices.DeleteFunc(slices.Clone(lookFor[i]), func(p string) bool { return !slices.Contains(s.facts.Platforms, p) })
		if slices.Contains(off, s.facts.Name) {
			lookFor[i] = nil
		}
		asking = asking || len(lookFor[i]) > 0
	}
	if !asking {
		return finds, nil
	}
	known, igdbAnswered := m.igdbProducts(ctx, game.GameID)
	for i, s := range m.sellers {
		products := known[s.facts.IGDBSource]
		if len(products) == 0 {
			products = stored[s.facts.Name]
		}
		if len(lookFor[i]) == 0 {
			finds[i].igdbProducts = products
			continue
		}
		// An IGDB that doesn't answer might name one.
		byTitle := s.facts.IGDBSource == 0 || (igdbAnswered && len(products) == 0)
		var f find
		err := m.withPatience(ctx, func(ctx context.Context) (err error) {
			f, err = m.find(ctx, s, game, products, byTitle, wanted, lookFor[i], region)
			return err
		})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil && !errors.Is(err, ErrNoAnswer) {
			return nil, err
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
	return finds, nil
}

// find looks at s for the products of game on platforms, some of the wanted
// ones. Products to list are for one of platforms; what the search finds
// for the other wanted ones counts as found, and as something to choose from.
// byTitle: the search may find one to list, not only ones to choose from.
func (m *Module) find(ctx context.Context, s registered, game wishlistedGame, igdbProducts []string, byTitle bool, wanted, platforms []string, region string) (find, error) {
	f := find{igdbProducts: igdbProducts}
	quotes, err := m.quotes(ctx, s, igdbProducts, region, nil)
	if err != nil {
		return f, err
	}
	var remaining []quote
	for _, id := range igdbProducts {
		if q, ok := quotes[id]; ok && q.State != enum.ListingGone && overlap(q.Platforms, platforms) && game.offers(q.Product, game.Title) {
			remaining = append(remaining, q)
		}
	}
	if len(remaining) > 0 {
		f.outcome = OutcomeFound
		f.listings = onlyOnes(game.followable(remaining), platforms)
		return f, nil
	}
	found, err := m.search(ctx, s, game.Title, region)
	if err != nil {
		return f, err
	}
	var matches []quote
	for _, q := range found {
		if q.State != enum.ListingGone && overlap(q.Platforms, wanted) && titleMatches(q.Title, game.Title) && game.offers(q.Product, game.Title) {
			matches = append(matches, q)
		}
	}
	f.outcome = OutcomeNotFound
	if len(matches) > 0 {
		f.outcome = OutcomeFound
	}
	if byTitle {
		f.listings = onlyTitled(game.followable(matches), game.Title, platforms)
	}
	return f, nil
}

// onlyTitled returns the product to list of matches, those that match the
// game's title: the only one, if it has just that title, is for one of platforms
// and isn't left out of the user's deal region.
func onlyTitled(matches []quote, title string, platforms []string) []quote {
	if len(matches) != 1 {
		return nil
	}
	q := matches[0]
	if plainTitle(q.Title) != plainTitle(title) || !overlap(q.Platforms, platforms) || q.State == enum.ListingNotInRegion {
		return nil
	}
	return matches
}

// onlyOnes returns the products that are the only one for one of platforms,
// each once.
func onlyOnes(products []quote, platforms []string) []quote {
	only := map[string]bool{}
	for _, p := range platforms {
		var ids []string
		for _, q := range products {
			if slices.Contains(q.Platforms, p) {
				ids = append(ids, q.ID)
			}
		}
		if len(ids) == 1 {
			only[ids[0]] = true
		}
	}
	var out []quote
	for _, q := range products {
		if only[q.ID] {
			out = append(out, q)
			delete(only, q.ID) // IGDB may name a product twice
		}
	}
	return out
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
	var ids map[int][]string
	err := m.withPatience(ctx, func(ctx context.Context) (err error) {
		ids, err = m.igdb.GameStoreIDs(ctx, gameID, sources)
		return err
	})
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
	GameID int    `bun:"game_id"`
	Title  string `bun:"title"`
	// Type is IGDB's game type, nil when it isn't known.
	Type       *int16 `bun:"igdb_game_type"`
	Wishlisted bool   `bun:"is_wishlisted"`
}

// wishlisted loads the user's wishlisted game. With lock it stays wishlisted
// until the transaction ends.
func wishlisted(ctx context.Context, db bun.IDB, userID, userGameID string, lock bool) (wishlistedGame, error) {
	query := `SELECT ug.game_id, g.title, g.igdb_game_type, ug.is_wishlisted FROM user_games ug JOIN games g ON g.id = ug.game_id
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
// tell: leave it for TakeStarted if it is on target.
func insertListing(ctx context.Context, tx bun.Tx, userGameID, sellerName string, q quote, minDiscount int, inRegion, tell bool) error {
	l := listingRow{ID: uuid.NewString(), UserGameID: userGameID, Seller: sellerName, ProductID: q.ID, Title: q.Title, URL: q.URL, Platforms: q.Platforms}
	if inRegion {
		l.see(q, minDiscount, true)
		if tell && l.onTarget(minDiscount) {
			l.PendingNotice = new(noticeStarted)
		}
	}
	if _, err := tx.NewRaw(
		`INSERT INTO price_listings (id, user_game_id, seller, product_id, title, url, state, price, regular_price, currency, platforms, checked_at, notified_price, pending_notice)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (user_game_id, seller, product_id) DO NOTHING`,
		l.ID, l.UserGameID, l.Seller, l.ProductID, l.Title, l.URL, l.State, l.Price, l.Regular, l.Currency, pgdialect.Array(l.Platforms), l.CheckedAt, l.NotifiedPrice, l.PendingNotice,
	).Exec(ctx); err != nil {
		return fmt.Errorf("insert listing: %w", err)
	}
	return nil
}

// Get returns a tracked game's Price target and Listings. It asks no Seller.
func (m *Module) Get(ctx context.Context, userID, userGameID string) (Tracking, error) {
	tr := Tracking{UserGameID: userGameID}
	target, err := loadTarget(ctx, m.db, userID, userGameID, false)
	if err != nil {
		return Tracking{}, err
	}
	tr.MinDiscount = target.MinDiscount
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
	names, err := LoadSellerNames(ctx, m.db)
	if err != nil {
		return Tracking{}, err
	}
	off, err := switchedOff(ctx, m.db)
	if err != nil {
		return Tracking{}, err
	}
	for _, s := range m.sellers {
		if slices.Contains(off, s.facts.Name) {
			continue
		}
		st := SellerTracking{Seller: s.facts.Name, SellerName: names.Of(s.facts.Name), Storefront: s.facts.Storefront}
		for _, o := range outcomes {
			if o.Seller == st.Seller {
				st.Outcome = o.Outcome
			}
		}
		st.NeverAsked = st.Outcome == "" && target.asks(s)
		for _, l := range rows {
			if l.Seller == st.Seller {
				st.Listings = append(st.Listings, l.listing(tr.MinDiscount))
			}
		}
		tr.Sellers = append(tr.Sellers, st)
	}
	return tr, nil
}

// target is the Price target of a tracked game, and the Platforms and
// Storefronts it is tracked for.
type target struct {
	MinDiscount int      `bun:"min_discount"`
	Platforms   []string `bun:"platforms,array"`
	Storefronts []string `bun:"storefronts,array"`
}

// asks reports whether the game is looked for at s.
func (t target) asks(s registered) bool {
	return slices.Contains(t.Storefronts, s.facts.Storefront) && overlap(s.facts.Platforms, t.Platforms)
}

// insertTarget starts the tracking of a game that isn't tracked, with t.
func insertTarget(ctx context.Context, tx bun.Tx, userGameID string, t target) error {
	if _, err := tx.NewRaw(
		`INSERT INTO price_targets (user_game_id, min_discount, platforms, storefronts) VALUES (?, ?, ?, ?)`,
		userGameID, t.MinDiscount, pgdialect.Array(t.Platforms), pgdialect.Array(append([]string{}, t.Storefronts...)),
	).Exec(ctx); err != nil {
		return fmt.Errorf("insert price target: %w", err)
	}
	return nil
}

// save stores the Platforms and Storefronts the game is tracked for.
func (t target) save(ctx context.Context, tx bun.Tx, userGameID string) error {
	if _, err := tx.NewRaw(
		`UPDATE price_targets SET platforms = ?, storefronts = ? WHERE user_game_id = ?`,
		pgdialect.Array(t.Platforms), pgdialect.Array(append([]string{}, t.Storefronts...)), userGameID,
	).Exec(ctx); err != nil {
		return fmt.Errorf("set what a price target is for: %w", err)
	}
	return nil
}

// loadTarget returns the target of the user's tracked game, or ErrNotTracked.
// With lock it stays as it is until the transaction ends.
func loadTarget(ctx context.Context, db bun.IDB, userID, userGameID string, lock bool) (target, error) {
	query := `SELECT t.min_discount, t.platforms, t.storefronts FROM price_targets t JOIN user_games ug ON ug.id = t.user_game_id
		WHERE t.user_game_id = ? AND ug.user_id = ?`
	if lock {
		query += ` FOR UPDATE OF t`
	}
	var out target
	err := db.NewRaw(query, userGameID, userID).Scan(ctx, &out)
	if errors.Is(err, sql.ErrNoRows) {
		return target{}, ErrNotTracked
	}
	if err != nil {
		return target{}, fmt.Errorf("load price target: %w", err)
	}
	return out, nil
}

// Stop ends the tracking of the user's game, dropping its Listings and Price
// target. The Platforms and Storefronts chosen for it stay.
func (m *Module) Stop(ctx context.Context, userID, userGameID string) error {
	return m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := loadTarget(ctx, tx, userID, userGameID, true); err != nil {
			return err
		}
		return endTracking(ctx, tx, userGameID)
	})
}

// LeaveWishlist drops everything kept of games that leave the Wishlist, in the
// caller's transaction: their tracking and what the user chose for them.
func LeaveWishlist(ctx context.Context, db bun.IDB, userGameIDs ...string) error {
	if len(userGameIDs) == 0 {
		return nil
	}
	for _, c := range []choice{platformsWanted, storefrontsWanted} {
		if err := c.clear(ctx, db, userGameIDs...); err != nil {
			return err
		}
	}
	return endTracking(ctx, db, userGameIDs...)
}

func endTracking(ctx context.Context, db bun.IDB, userGameIDs ...string) error {
	if _, err := db.NewRaw(`DELETE FROM price_targets WHERE user_game_id IN (?)`, bun.List(userGameIDs)).Exec(ctx); err != nil {
		return fmt.Errorf("end price tracking: %w", err)
	}
	return nil
}
