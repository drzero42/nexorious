package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// maxAddedProducts is how many Listings one request can add.
const maxAddedProducts = 50

// PriceTrackingHandler handles price tracking of wishlisted games; the rules
// are internal/pricetracking's.
type PriceTrackingHandler struct {
	db     *bun.DB
	lc     *joblifecycle.Module
	prices *pricetracking.Module
}

// NewPriceTrackingHandler constructs a PriceTrackingHandler.
func NewPriceTrackingHandler(db *bun.DB, lc *joblifecycle.Module, prices *pricetracking.Module) *PriceTrackingHandler {
	return &PriceTrackingHandler{db: db, lc: lc, prices: prices}
}

// RegisterRoutes registers the user's routes on e and the switch on
// adminGroup. While price tracking is switched off, only GET
// /api/price-tracking, which says so, and the switch itself answer.
func (h *PriceTrackingHandler) RegisterRoutes(e *echo.Echo, adminGroup *echo.Group) {
	authed := auth.AuthMiddleware(h.db)
	e.GET("/api/price-tracking", h.HandleGet, authed)
	e.PUT("/api/price-tracking/defaults", h.HandleSaveDefaults, authed, h.whileOn)
	e.POST("/api/price-tracking/check", h.HandleCheckNow, authed, h.whileOn)
	e.POST("/api/price-tracking/track-all", h.HandleTrackAll, authed, h.whileOn)

	game := e.Group("/api/user-games/:id/price-tracking", authed, h.whileOn)
	game.GET("", h.HandleGetGame)
	game.POST("", h.HandleTrack)
	game.PATCH("", h.HandleSetMinDiscount)
	game.DELETE("", h.HandleStop)
	game.PUT("/platforms", h.HandleSetPlatforms)
	game.DELETE("/platforms", h.HandleDefaultPlatforms)
	game.GET("/storefronts", h.HandleFindStorefronts)
	game.PUT("/storefronts", h.HandleSetStorefronts)
	game.DELETE("/storefronts", h.HandleDefaultStorefronts)
	game.GET("/sellers/:seller/products", h.HandleListProducts)
	game.POST("/sellers/:seller/listings", h.HandleAddListings)
	game.PATCH("/listings/:listing_id", h.HandleSetMaxPrice)
	game.DELETE("/listings/:listing_id", h.HandleRemoveListing)

	adminGroup.PUT("/api/admin/price-tracking", h.HandleSwitch)
}

// whileOn refuses the request while price tracking is switched off.
func (h *PriceTrackingHandler) whileOn(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if err := refuseWhileOff(c.Request().Context(), h.db); err != nil {
			return err
		}
		return next(c)
	}
}

// refuseWhileOff returns the refusal while price tracking is switched off.
func refuseWhileOff(ctx context.Context, db bun.IDB) error {
	on, err := pricetracking.Enabled(ctx, db)
	if err != nil {
		return dbError(ctx, "price tracking: load switch", err)
	}
	if !on {
		return apierror.New(apierror.PriceTrackingOff)
	}
	return nil
}

// priceTrackingError maps an error of internal/pricetracking to its response.
func priceTrackingError(c *echo.Context, msg string, err error) error {
	switch {
	case errors.Is(err, pricetracking.ErrNotFound):
		return apierror.New(apierror.NotFound)
	case errors.Is(err, pricetracking.ErrNotWishlisted):
		return apierror.New(apierror.NotOnWishlist)
	case errors.Is(err, pricetracking.ErrNotTracked):
		return apierror.New(apierror.GameNotTracked)
	case errors.Is(err, pricetracking.ErrNoAnswer):
		slog.WarnContext(c.Request().Context(), msg, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.SellerUnavailable)
	case errors.Is(err, pricetracking.ErrInvalid):
		return echo.NewHTTPError(http.StatusUnprocessableEntity, err.Error())
	}
	return dbError(c.Request().Context(), msg, err)
}

type priceDefaultsJSON struct {
	// Storefronts and Platforms can be left out when saving, which keeps what is
	// stored: the ones the user chose, or that they chose none.
	Storefronts []string           `json:"storefronts"`
	Platforms   []string           `json:"platforms"`
	MinDiscount int                `json:"min_discount"`
	Frequency   enum.SyncFrequency `json:"frequency"`
	// Confirmed is false until the user has saved them once. Not read.
	Confirmed bool `json:"confirmed"`
}

type priceTrackingResponse struct {
	// Enabled is the admin's switch.
	Enabled bool `json:"enabled"`
	// HumbleBundle is whether the admin lets the server ask Humble Bundle.
	HumbleBundle bool `json:"humble_bundle"`
	// Storefronts are the slugs of the Storefronts whose prices can be tracked.
	Storefronts []string `json:"storefronts"`
	// TracksAny is whether the user tracks a game.
	TracksAny bool `json:"tracks_any"`
	// HasUntracked is whether a game on the user's Wishlist isn't tracked.
	HasUntracked bool              `json:"has_untracked"`
	Defaults     priceDefaultsJSON `json:"defaults"`
}

// HandleGet handles GET /api/price-tracking: whether price tracking is on,
// what the user tracks, and their defaults.
func (h *PriceTrackingHandler) HandleGet(c *echo.Context) error {
	ctx := c.Request().Context()
	on, err := pricetracking.Enabled(ctx, h.db)
	if err != nil {
		return dbError(ctx, "price tracking: load switch", err)
	}
	humble, err := pricetracking.HumbleBundleEnabled(ctx, h.db)
	if err != nil {
		return dbError(ctx, "price tracking: load Humble Bundle switch", err)
	}
	storefronts, err := h.prices.Offered(ctx)
	if err != nil {
		return dbError(ctx, "price tracking: load storefronts", err)
	}
	userID := auth.UserIDFromContext(c)
	d, err := h.prices.Defaults(ctx, userID)
	if err != nil {
		return dbError(ctx, "price tracking: load defaults", err)
	}
	tracks, err := pricetracking.TracksAny(ctx, h.db, userID)
	if err != nil {
		return dbError(ctx, "price tracking: look for tracked games", err)
	}
	untracked, err := pricetracking.HasUntracked(ctx, h.db, userID)
	if err != nil {
		return dbError(ctx, "price tracking: look for untracked games", err)
	}
	return c.JSON(http.StatusOK, priceTrackingResponse{
		Enabled: on, HumbleBundle: humble, Storefronts: storefronts, TracksAny: tracks, HasUntracked: untracked, Defaults: priceDefaultsJSON(d),
	})
}

// HandleSaveDefaults handles PUT /api/price-tracking/defaults.
func (h *PriceTrackingHandler) HandleSaveDefaults(c *echo.Context) error {
	var req priceDefaultsJSON
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	ctx := context.WithoutCancel(c.Request().Context())
	if err := h.prices.SaveDefaults(ctx, auth.UserIDFromContext(c), pricetracking.Defaults(req)); err != nil {
		return priceTrackingError(c, "price tracking: save defaults", err)
	}
	return h.HandleGet(c)
}

// HandleCheckNow handles POST /api/price-tracking/check, which starts a Price
// check the user looks at the result of. job_id is null when there is nothing
// to check.
func (h *PriceTrackingHandler) HandleCheckNow(c *echo.Context) error {
	ctx := context.WithoutCancel(c.Request().Context())
	created, err := tasks.StartPriceCheck(ctx, h.db, h.lc, auth.UserIDFromContext(c), models.JobSourceManual)
	if err != nil {
		return dbError(ctx, "price tracking: start check", err)
	}
	return jobStarted(c, created)
}

// HandleTrackAll handles POST /api/price-tracking/track-all, which starts
// tracking every game on the user's Wishlist in a Job. job_id is null when all
// are tracked.
func (h *PriceTrackingHandler) HandleTrackAll(c *echo.Context) error {
	ctx := context.WithoutCancel(c.Request().Context())
	created, err := tasks.StartTrackAll(ctx, h.db, h.lc, auth.UserIDFromContext(c))
	if err != nil {
		return dbError(ctx, "price tracking: start track all", err)
	}
	return jobStarted(c, created)
}

// jobStarted answers with the Job that does the work, null when there is none
// to do.
func jobStarted(c *echo.Context, created joblifecycle.Created) error {
	var jobID *string
	if created.JobID != "" {
		jobID = &created.JobID
	}
	return c.JSON(http.StatusAccepted, map[string]*string{"job_id": jobID})
}

// priceSummaryJSON is a tracked game's prices in a list: its best one, or why
// it has none.
type priceSummaryJSON struct {
	Best *bestPriceJSON `json:"best"`
	// NoPrice is empty when there is a best price.
	NoPrice pricetracking.NoPrice `json:"no_price"`
}

type bestPriceJSON struct {
	State enum.ListingState `json:"state"`
	// Price is null for a free product that comes without one.
	Price    *priceJSON `json:"price"`
	Discount int        `json:"discount"`
	OnTarget bool       `json:"on_target"`
	Seller   string     `json:"seller"`
	// SellerName is what the user knows the Seller by.
	SellerName string `json:"seller_name"`
	// Storefront is the slug of the one the Seller's products redeem on.
	Storefront string `json:"storefront"`
	// Edition is the product's title, empty when it is only the game's.
	Edition string `json:"edition"`
}

func toPriceSummaryJSON(s pricetracking.Summary) *priceSummaryJSON {
	out := &priceSummaryJSON{NoPrice: s.NoPrice}
	if b := s.Best; b != nil {
		out.Best = &bestPriceJSON{
			State: b.Listing.State, Price: toPriceJSON(b.Listing.Price), Discount: b.Listing.Discount, OnTarget: b.Listing.OnTarget,
			Seller: b.Seller, SellerName: b.SellerName, Storefront: b.Storefront, Edition: b.Edition,
		}
	}
	return out
}

type priceJSON struct {
	// In hundredths of the currency.
	Current  int64  `json:"current"`
	Regular  int64  `json:"regular"`
	Currency string `json:"currency"`
}

type priceListingJSON struct {
	ID        string `json:"id"`
	ProductID string `json:"product_id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	// State is empty until the price is looked up in the user's deal region.
	State            enum.ListingState `json:"state"`
	Price            *priceJSON        `json:"price"`
	Discount         int               `json:"discount"`
	OnTarget         bool              `json:"on_target"`
	CheckedAt        *time.Time        `json:"checked_at"`
	MaxPrice         *int64            `json:"max_price"`
	MaxPriceCurrency string            `json:"max_price_currency"`
	MaxPriceIgnored  bool              `json:"max_price_ignored"`
}

type priceSellerJSON struct {
	Seller string `json:"seller"`
	// SellerName is what the user knows the Seller by.
	SellerName string                `json:"seller_name"`
	Storefront string                `json:"storefront"`
	Outcome    pricetracking.Outcome `json:"outcome"`
	// NeverAsked: the game is wanted from this Seller, but was never looked for
	// there.
	NeverAsked bool               `json:"never_asked"`
	Listings   []priceListingJSON `json:"listings"`
}

type gamePriceTrackingResponse struct {
	// Platforms are those the game is wanted on, and PlatformsChosen whether
	// the user chose them for this game.
	Platforms       []string `json:"platforms"`
	PlatformsChosen bool     `json:"platforms_chosen"`
	// Storefronts are the slugs of those the user would buy the game from, and
	// StorefrontsChosen whether they chose them for this game.
	Storefronts       []string `json:"storefronts"`
	StorefrontsChosen bool     `json:"storefronts_chosen"`
	Tracked           bool     `json:"tracked"`
	// Zero and empty while the game is not tracked.
	MinDiscount int               `json:"min_discount"`
	Sellers     []priceSellerJSON `json:"sellers"`
}

func toPriceJSON(p *seller.Price) *priceJSON {
	if p == nil {
		return nil
	}
	return &priceJSON{Current: p.Current, Regular: p.Regular, Currency: p.Currency}
}

// HandleGetGame handles GET /api/user-games/:id/price-tracking, and answers
// every change of a game's tracking.
func (h *PriceTrackingHandler) HandleGetGame(c *echo.Context) error {
	ctx, userID, userGameID := c.Request().Context(), auth.UserIDFromContext(c), c.Param("id")
	wanted, err := h.prices.WantedPlatforms(ctx, userID, userGameID)
	if err != nil {
		return priceTrackingError(c, "price tracking: load wanted platforms", err)
	}
	storefronts, storefrontsChosen, err := h.prices.WantedStorefronts(ctx, userID, userGameID)
	if err != nil {
		return priceTrackingError(c, "price tracking: load wanted storefronts", err)
	}
	resp := gamePriceTrackingResponse{
		Platforms: wanted.Platforms, PlatformsChosen: wanted.Chosen,
		Storefronts: storefronts, StorefrontsChosen: storefrontsChosen, Sellers: []priceSellerJSON{},
	}
	tr, err := h.prices.Get(ctx, userID, userGameID)
	if errors.Is(err, pricetracking.ErrNotTracked) {
		return c.JSON(http.StatusOK, resp)
	}
	if err != nil {
		return priceTrackingError(c, "price tracking: load tracked game", err)
	}
	resp.Tracked, resp.MinDiscount = true, tr.MinDiscount
	for _, s := range tr.Sellers {
		out := priceSellerJSON{Seller: s.Seller, SellerName: s.SellerName, Storefront: s.Storefront, Outcome: s.Outcome, NeverAsked: s.NeverAsked, Listings: []priceListingJSON{}}
		for _, l := range s.Listings {
			out.Listings = append(out.Listings, priceListingJSON{
				ID: l.ID, ProductID: l.ProductID, Title: l.Title, URL: l.URL, State: l.State, Price: toPriceJSON(l.Price), Discount: l.Discount,
				OnTarget: l.OnTarget, CheckedAt: l.CheckedAt, MaxPrice: l.MaxPrice, MaxPriceCurrency: l.MaxPriceCurrency, MaxPriceIgnored: l.MaxPriceIgnored,
			})
		}
		resp.Sellers = append(resp.Sellers, out)
	}
	return c.JSON(http.StatusOK, resp)
}

// change runs a change of the game in the path and answers with the game's
// tracking after it. msg logs a failure.
func (h *PriceTrackingHandler) change(c *echo.Context, msg string, do func(ctx context.Context, userID, userGameID string) error) error {
	ctx := context.WithoutCancel(c.Request().Context())
	if err := do(ctx, auth.UserIDFromContext(c), c.Param("id")); err != nil {
		return priceTrackingError(c, msg, err)
	}
	return h.HandleGetGame(c)
}

// HandleTrack handles POST /api/user-games/:id/price-tracking.
func (h *PriceTrackingHandler) HandleTrack(c *echo.Context) error {
	return h.change(c, "price tracking: track game", func(ctx context.Context, userID, userGameID string) error {
		_, err := h.prices.Track(ctx, userID, userGameID)
		return err
	})
}

// HandleStop handles DELETE /api/user-games/:id/price-tracking.
func (h *PriceTrackingHandler) HandleStop(c *echo.Context) error {
	return h.change(c, "price tracking: stop tracking", h.prices.Stop)
}

// HandleSetMinDiscount handles PATCH /api/user-games/:id/price-tracking.
func (h *PriceTrackingHandler) HandleSetMinDiscount(c *echo.Context) error {
	var req struct {
		MinDiscount int `json:"min_discount"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	return h.change(c, "price tracking: set minimum discount", func(ctx context.Context, userID, userGameID string) error {
		return h.prices.SetMinDiscount(ctx, userID, userGameID, req.MinDiscount)
	})
}

// HandleSetPlatforms handles PUT /api/user-games/:id/price-tracking/platforms.
func (h *PriceTrackingHandler) HandleSetPlatforms(c *echo.Context) error {
	var req struct {
		Platforms []string `json:"platforms"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	return h.change(c, "price tracking: set wanted platforms", func(ctx context.Context, userID, userGameID string) error {
		return h.prices.SetWantedPlatforms(ctx, userID, userGameID, req.Platforms)
	})
}

// HandleDefaultPlatforms handles DELETE
// /api/user-games/:id/price-tracking/platforms: the game goes back to the
// user's default Platforms.
func (h *PriceTrackingHandler) HandleDefaultPlatforms(c *echo.Context) error {
	return h.change(c, "price tracking: use default platforms", h.prices.WantDefaultPlatforms)
}

type storefrontOutcomeJSON struct {
	Storefront string                `json:"storefront"`
	Outcome    pricetracking.Outcome `json:"outcome"`
}

// HandleFindStorefronts handles GET
// /api/user-games/:id/price-tracking/storefronts, which looks for the game at
// every Storefront that sells for its Platforms, to choose from.
func (h *PriceTrackingHandler) HandleFindStorefronts(c *echo.Context) error {
	found, err := h.prices.FindStorefronts(c.Request().Context(), auth.UserIDFromContext(c), c.Param("id"))
	if err != nil {
		return priceTrackingError(c, "price tracking: find storefronts", err)
	}
	out := []storefrontOutcomeJSON{}
	for _, f := range found {
		out = append(out, storefrontOutcomeJSON(f))
	}
	return c.JSON(http.StatusOK, map[string]any{"storefronts": out})
}

// HandleSetStorefronts handles PUT
// /api/user-games/:id/price-tracking/storefronts.
func (h *PriceTrackingHandler) HandleSetStorefronts(c *echo.Context) error {
	var req struct {
		Storefronts []string `json:"storefronts"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	return h.change(c, "price tracking: set wanted storefronts", func(ctx context.Context, userID, userGameID string) error {
		return h.prices.SetWantedStorefronts(ctx, userID, userGameID, req.Storefronts)
	})
}

// HandleDefaultStorefronts handles DELETE
// /api/user-games/:id/price-tracking/storefronts: the game goes back to the
// user's default Storefronts.
func (h *PriceTrackingHandler) HandleDefaultStorefronts(c *echo.Context) error {
	return h.change(c, "price tracking: use default storefronts", h.prices.WantDefaultStorefronts)
}

type priceProductJSON struct {
	ID        string            `json:"id"`
	Title     string            `json:"title"`
	URL       string            `json:"url"`
	Platforms []string          `json:"platforms"`
	State     enum.ListingState `json:"state"`
	Price     *priceJSON        `json:"price"`
	Discount  int               `json:"discount"`
	Listed    bool              `json:"listed"`
}

// HandleListProducts handles GET
// /api/user-games/:id/price-tracking/sellers/:seller/products, the products to
// choose Listings from. q is the text to search for, by default the title.
func (h *PriceTrackingHandler) HandleListProducts(c *echo.Context) error {
	choices, err := h.prices.Choices(c.Request().Context(), auth.UserIDFromContext(c), c.Param("id"), c.Param("seller"), c.QueryParam("q"))
	if err != nil {
		return priceTrackingError(c, "price tracking: list products", err)
	}
	out := []priceProductJSON{}
	for _, ch := range choices {
		p := ch.Product
		out = append(out, priceProductJSON{
			ID: p.ID, Title: p.Title, URL: p.URL, Platforms: p.Platforms, State: p.State, Price: toPriceJSON(p.Price), Discount: ch.Discount, Listed: ch.Listed,
		})
	}
	return c.JSON(http.StatusOK, map[string]any{"products": out})
}

// HandleAddListings handles POST
// /api/user-games/:id/price-tracking/sellers/:seller/listings.
func (h *PriceTrackingHandler) HandleAddListings(c *echo.Context) error {
	var req struct {
		ProductIDs []string `json:"product_ids"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	if len(req.ProductIDs) > maxAddedProducts {
		return echo.NewHTTPError(http.StatusUnprocessableEntity, "too many product_ids")
	}
	return h.change(c, "price tracking: add listings", func(ctx context.Context, userID, userGameID string) error {
		_, err := h.prices.AddListings(ctx, userID, userGameID, c.Param("seller"), req.ProductIDs)
		return err
	})
}

// HandleSetMaxPrice handles PATCH
// /api/user-games/:id/price-tracking/listings/:listing_id. max_price is in
// hundredths of the currency of the Listing's price, and null for none.
func (h *PriceTrackingHandler) HandleSetMaxPrice(c *echo.Context) error {
	var req struct {
		MaxPrice *int64 `json:"max_price"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	return h.change(c, "price tracking: set maximum price", func(ctx context.Context, userID, _ string) error {
		return h.prices.SetMaxPrice(ctx, userID, c.Param("listing_id"), req.MaxPrice)
	})
}

// HandleRemoveListing handles DELETE
// /api/user-games/:id/price-tracking/listings/:listing_id.
func (h *PriceTrackingHandler) HandleRemoveListing(c *echo.Context) error {
	return h.change(c, "price tracking: remove listing", func(ctx context.Context, userID, _ string) error {
		return h.prices.RemoveListing(ctx, userID, c.Param("listing_id"))
	})
}

// HandleSwitch handles PUT /api/admin/price-tracking, which switches price
// tracking on or off for the server, and whether it asks Humble Bundle. What is
// left out stays as it is.
func (h *PriceTrackingHandler) HandleSwitch(c *echo.Context) error {
	var req struct {
		Enabled      *bool `json:"enabled"`
		HumbleBundle *bool `json:"humble_bundle"`
	}
	if err := c.Bind(&req); err != nil || req.Enabled == nil && req.HumbleBundle == nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	ctx := context.WithoutCancel(c.Request().Context())
	if req.HumbleBundle != nil {
		if err := pricetracking.SetHumbleBundleEnabled(ctx, h.db, *req.HumbleBundle); err != nil {
			return dbWriteGenericError(ctx, "price tracking: switch Humble Bundle", err)
		}
	}
	if req.Enabled != nil {
		if err := tasks.SwitchPriceTracking(ctx, h.db, h.lc, *req.Enabled); err != nil {
			return dbWriteGenericError(ctx, "price tracking: switch", err)
		}
	}
	return h.HandleGet(c)
}
