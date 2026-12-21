package api

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/dlcimport"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/pool"
	"github.com/drzero42/nexorious/internal/storefront"
	"github.com/drzero42/nexorious/internal/usergame"
)

// AdminResetHandler exposes POST /api/auth/admin/reset.
type AdminResetHandler struct {
	db *bun.DB
	lc *joblifecycle.Module
}

// NewAdminResetHandler constructs an AdminResetHandler.
func NewAdminResetHandler(db *bun.DB, lc *joblifecycle.Module) *AdminResetHandler {
	return &AdminResetHandler{db: db, lc: lc}
}

// HandleReset handles POST /api/auth/admin/reset.
// In one transaction it deletes every user's games, tags, pools, Jobs, sync
// configs, external games, Owned extras and Epic metadata cache through the modules that
// own them, then every non-admin user. It keeps the admin accounts with
// their sessions, API keys, settings and notifications, the catalog tables and
// the backup config.
func (h *AdminResetHandler) HandleReset(c *echo.Context) error {
	ctx := context.WithoutCancel(c.Request().Context())
	var deleted int64
	err := h.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var err error
		if deleted, err = usergame.DeleteForAllUsers(ctx, tx); err != nil {
			return err
		}
		if err := pool.DeleteForAllUsers(ctx, tx); err != nil {
			return err
		}
		// River jobs that belong to no Job are left alone.
		if err := h.lc.DeleteAll(ctx, tx); err != nil {
			return err
		}
		if err := storefront.DeleteAllSyncConfigs(ctx, tx); err != nil {
			return err
		}
		if err := usergame.DeleteAllTags(ctx, tx); err != nil {
			return err
		}
		if err := externalgame.DeleteForAllUsers(ctx, tx); err != nil {
			return err
		}
		if err := dlcimport.DeleteForAllUsers(ctx, tx); err != nil {
			return err
		}
		if err := storefront.DeleteAllEpicMetadataCaches(ctx, tx); err != nil {
			return err
		}
		// Non-admin users, with everything that cascades from them.
		if _, err := tx.NewRaw("DELETE FROM users WHERE NOT is_admin").Exec(ctx); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "admin reset: transaction failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.DatabaseError).InErrorField()
	}
	return c.JSON(http.StatusOK, map[string]any{"deleted": deleted})
}
