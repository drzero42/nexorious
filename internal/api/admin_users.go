package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/twofactor"
)

// adminUserResponse is the serialised user shape returned by every admin endpoint.
// It deliberately omits password_hash.
type adminUserResponse struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	IsActive bool   `json:"is_active"`
	IsAdmin  bool   `json:"is_admin"`
	// TwoFactorEnabled is whether the user has Two-factor sign-in on.
	TwoFactorEnabled bool      `json:"two_factor_enabled"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func newAdminUserResponse(u *models.User, twoFactorOn bool) adminUserResponse {
	return adminUserResponse{
		ID:               u.ID,
		Username:         u.Username,
		IsActive:         u.IsActive,
		IsAdmin:          u.IsAdmin,
		TwoFactorEnabled: twoFactorOn,
		CreatedAt:        u.CreatedAt,
		UpdatedAt:        u.UpdatedAt,
	}
}

// adminCreateUserRequest is the body for POST /api/auth/admin/users.
type adminCreateUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	IsAdmin  bool   `json:"is_admin"`
}

// adminUpdateUserRequest is the body for PUT /api/auth/admin/users/:id.
// Pointer fields distinguish "absent" from "explicit zero".
type adminUpdateUserRequest struct {
	Username *string `json:"username,omitempty"`
	IsActive *bool   `json:"is_active,omitempty"`
	IsAdmin  *bool   `json:"is_admin,omitempty"`
}

// adminResetPasswordRequest is the body for PUT /api/auth/admin/users/:id/password.
type adminResetPasswordRequest struct {
	NewPassword string `json:"new_password"`
	// RevokeAPIKeys also revokes all of the user's API keys, for when someone
	// else may have had access to the account. Off by default.
	RevokeAPIKeys bool `json:"revoke_api_keys"`
}

// adminDeletionImpactResponse summarises the rows that will cascade-delete with a user.
type adminDeletionImpactResponse struct {
	UserID           string `json:"user_id"`
	Username         string `json:"username"`
	TotalGames       int    `json:"total_games"`
	TotalTags        int    `json:"total_tags"`
	TotalImportJobs  int    `json:"total_import_jobs"`
	TotalExportJobs  int    `json:"total_export_jobs"`
	TotalSyncJobs    int    `json:"total_sync_jobs"`
	TotalSyncConfigs int    `json:"total_sync_configs"`
	TotalSessions    int    `json:"total_sessions"`
	Warning          string `json:"warning"`
}

// adminSuccessResponse is a simple message envelope used by reset password and delete.
type adminSuccessResponse struct {
	Message string `json:"message"`
}

// AdminUsersHandler exposes the /api/auth/admin/users/* endpoints.
type AdminUsersHandler struct {
	db *bun.DB
	lc *joblifecycle.Module
}

// NewAdminUsersHandler constructs an AdminUsersHandler.
func NewAdminUsersHandler(db *bun.DB, lc *joblifecycle.Module) *AdminUsersHandler {
	return &AdminUsersHandler{db: db, lc: lc}
}

// RegisterRoutes registers all admin user management routes on the given group.
// The caller is responsible for applying AuthMiddleware + AdminMiddleware to the group.
func (h *AdminUsersHandler) RegisterRoutes(g *echo.Group) {
	g.POST("/api/auth/admin/users", h.HandleCreate)
	g.GET("/api/auth/admin/users", h.HandleList)
	g.PUT("/api/auth/admin/users/:id/password", h.HandleResetPassword)
	g.DELETE("/api/auth/admin/users/:id/two-factor", h.HandleResetTwoFactor)
	g.GET("/api/auth/admin/users/:id/deletion-impact", h.HandleDeletionImpact)
	g.GET("/api/auth/admin/users/:id", h.HandleGet)
	g.PUT("/api/auth/admin/users/:id", h.HandleUpdate)
	g.DELETE("/api/auth/admin/users/:id", h.HandleDelete)
}

// HandleCreate creates a new user. Admin-only.
func (h *AdminUsersHandler) HandleCreate(c *echo.Context) error {
	var req adminCreateUserRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody).InErrorField()
	}

	username, usernameErr := auth.CheckUsername(req.Username)
	if usernameErr != nil {
		return usernameError(usernameErr).InErrorField()
	}
	if req.Password == "" {
		return apierror.New(apierror.PasswordRequired).InErrorField()
	}
	switch err := auth.CheckPasswordLen(req.Password); {
	case errors.Is(err, auth.ErrPasswordTooShort):
		return apierror.New(apierror.PasswordTooShort, apierror.P("min", auth.MinPasswordLen)).InErrorField()
	case errors.Is(err, auth.ErrPasswordTooLong):
		return apierror.New(apierror.PasswordTooLong, apierror.P("max", auth.MaxPasswordLen)).InErrorField()
	}

	ctx := c.Request().Context()

	// Uniqueness check (case-sensitive, matching the existing users.username index).
	var existing int
	err := h.db.QueryRowContext(ctx,
		"SELECT 1 FROM users WHERE username = ? LIMIT 1", username,
	).Scan(&existing)
	if err == nil {
		return apierror.New(apierror.UsernameTaken).InErrorField()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		logDBError(ctx, "admin create user: uniqueness check", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), auth.BcryptCost)
	if err != nil {
		slog.ErrorContext(ctx, "admin create user: bcrypt", logging.KeyErr, err)
		return apierror.New(apierror.InternalError).InErrorField()
	}

	now := time.Now().UTC()
	user := &models.User{
		ID:           uuid.NewString(),
		Username:     username,
		PasswordHash: string(hash),
		IsActive:     true,
		IsAdmin:      req.IsAdmin,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if _, err := h.db.NewInsert().Model(user).Exec(context.WithoutCancel(ctx)); err != nil {
		slog.ErrorContext(ctx, "admin create user: insert", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError).InErrorField()
	}

	if err := notify.SeedDefaultSubscriptions(context.WithoutCancel(ctx), h.db, user.ID, user.IsAdmin); err != nil {
		slog.ErrorContext(ctx, "admin create user: seed notification subscriptions", "target_user_id", user.ID, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}

	return c.JSON(http.StatusCreated, newAdminUserResponse(user, false))
}

// HandleList returns all users, newest first.
func (h *AdminUsersHandler) HandleList(c *echo.Context) error {
	ctx := c.Request().Context()
	var users []models.User
	if err := h.db.NewSelect().Model(&users).Order("created_at DESC").Scan(ctx); err != nil {
		logDBError(ctx, "admin list users: scan", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}
	twoFactorOn, err := twofactor.UsersOn(ctx, h.db)
	if err != nil {
		logDBError(ctx, "admin list users: two-factor", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}
	out := make([]adminUserResponse, 0, len(users))
	for i := range users {
		out = append(out, newAdminUserResponse(&users[i], twoFactorOn[users[i].ID]))
	}
	return c.JSON(http.StatusOK, out)
}

// HandleGet returns a single user by ID.
func (h *AdminUsersHandler) HandleGet(c *echo.Context) error {
	id := c.Param("id")
	user, err := h.loadUser(c.Request().Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.UserNotFound).InErrorField()
		}
		logDBError(c.Request().Context(), "admin get user: scan", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}
	return h.answerUser(c, user)
}

// answerUser answers with the user, including whether Two-factor sign-in is on.
func (h *AdminUsersHandler) answerUser(c *echo.Context, user *models.User) error {
	on, err := twofactor.IsOn(c.Request().Context(), h.db, user.ID)
	if err != nil {
		logDBError(c.Request().Context(), "admin user: two-factor", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}
	return c.JSON(http.StatusOK, newAdminUserResponse(user, on))
}

// HandleUpdate applies a partial update to the user.
func (h *AdminUsersHandler) HandleUpdate(c *echo.Context) error {
	id := c.Param("id")
	var req adminUpdateUserRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody).InErrorField()
	}

	ctx := c.Request().Context()
	user, err := h.loadUser(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.UserNotFound).InErrorField()
		}
		logDBError(ctx, "admin update user: load", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}

	currentUserID := auth.UserIDFromContext(c)

	// Self-protection
	if req.IsActive != nil && !*req.IsActive && id == currentUserID {
		return apierror.New(apierror.CannotDeactivateSelf).InErrorField()
	}
	if req.IsAdmin != nil && !*req.IsAdmin && id == currentUserID {
		return apierror.New(apierror.CannotDemoteSelf).InErrorField()
	}

	// Apply username change with validation + uniqueness against other rows.
	// An unchanged username is left alone, so the admin can still save the
	// user's other fields: one sent back exactly as stored (a name stored
	// with surrounding whitespace before every rename trimmed), or one equal
	// to it once trimmed, even outside the length limits.
	if req.Username != nil && *req.Username != user.Username {
		newName, checkErr := auth.CheckUsername(*req.Username)
		if errors.Is(checkErr, auth.ErrUsernameRequired) {
			return usernameError(checkErr).InErrorField()
		}
		if newName != user.Username {
			if checkErr != nil {
				return usernameError(checkErr).InErrorField()
			}
			var existing int
			err := h.db.QueryRowContext(ctx,
				"SELECT 1 FROM users WHERE username = ? AND id != ? LIMIT 1",
				newName, id,
			).Scan(&existing)
			if err == nil {
				return apierror.New(apierror.UsernameTaken).InErrorField()
			}
			if !errors.Is(err, sql.ErrNoRows) {
				logDBError(ctx, "admin update user: uniqueness check", err)
				return apierror.New(apierror.InternalError).InErrorField()
			}
			user.Username = newName
		}
	}

	deactivating := false
	if req.IsActive != nil {
		if !*req.IsActive && user.IsActive {
			deactivating = true
		}
		user.IsActive = *req.IsActive
	}
	if req.IsAdmin != nil {
		user.IsAdmin = *req.IsAdmin
	}

	user.UpdatedAt = time.Now().UTC()

	err = h.db.RunInTx(context.WithoutCancel(ctx), nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewUpdate().Model(user).WherePK().Exec(ctx); err != nil {
			return err
		}
		if deactivating {
			if _, err := tx.NewDelete().
				Model((*models.UserSession)(nil)).
				Where("user_id = ?", id).
				Exec(ctx); err != nil {
				return err
			}
			return twofactor.VoidPendingLogins(ctx, tx, id)
		}
		return nil
	})
	if err != nil {
		slog.ErrorContext(ctx, "admin update user: tx", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError).InErrorField()
	}

	return h.answerUser(c, user)
}

// HandleResetPassword sets a new password and wipes all sessions for the target
// user, and with revoke_api_keys revokes all their API keys too.
func (h *AdminUsersHandler) HandleResetPassword(c *echo.Context) error {
	id := c.Param("id")
	var req adminResetPasswordRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody).InErrorField()
	}
	if req.NewPassword == "" {
		return apierror.New(apierror.NewPasswordRequired).InErrorField()
	}
	switch err := auth.CheckPasswordLen(req.NewPassword); {
	case errors.Is(err, auth.ErrPasswordTooShort):
		return apierror.New(apierror.NewPasswordTooShort, apierror.P("min", auth.MinPasswordLen)).InErrorField()
	case errors.Is(err, auth.ErrPasswordTooLong):
		return apierror.New(apierror.NewPasswordTooLong, apierror.P("max", auth.MaxPasswordLen)).InErrorField()
	}

	ctx := c.Request().Context()
	if _, err := h.loadUser(ctx, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.UserNotFound).InErrorField()
		}
		logDBError(ctx, "admin reset password: load", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), auth.BcryptCost)
	if err != nil {
		slog.ErrorContext(ctx, "admin reset password: bcrypt", logging.KeyErr, err)
		return apierror.New(apierror.InternalError).InErrorField()
	}

	now := time.Now().UTC()
	err = h.db.RunInTx(context.WithoutCancel(ctx), nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`,
			string(hash), now, id,
		); err != nil {
			return err
		}
		if _, err := tx.NewDelete().
			Model((*models.UserSession)(nil)).
			Where("user_id = ?", id).
			Exec(ctx); err != nil {
			return err
		}
		if err := twofactor.VoidPendingLogins(ctx, tx, id); err != nil {
			return err
		}
		if req.RevokeAPIKeys {
			if err := revokeAllAPIKeys(ctx, tx, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		slog.ErrorContext(ctx, "admin reset password: tx", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError).InErrorField()
	}

	return c.JSON(http.StatusOK, adminSuccessResponse{
		Message: "Password reset successfully. User will need to log in again.",
	})
}

// HandleResetTwoFactor turns another user's Two-factor sign-in off and signs
// them out everywhere. Admins turn off their own in the settings, with a code;
// the refusal here keeps this from being a way around it.
func (h *AdminUsersHandler) HandleResetTwoFactor(c *echo.Context) error {
	id := c.Param("id")
	ctx := c.Request().Context()
	if id == auth.UserIDFromContext(c) {
		return apierror.New(apierror.CannotResetOwnTwoFactor).InErrorField()
	}
	wasOn, err := twofactor.Reset(context.WithoutCancel(ctx), h.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return apierror.New(apierror.UserNotFound).InErrorField()
	}
	if err != nil {
		logDBError(ctx, "admin reset two-factor", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}
	if !wasOn {
		return apierror.New(apierror.TwoFactorNotOn).InErrorField()
	}
	return c.JSON(http.StatusOK, adminSuccessResponse{
		Message: "Two-factor sign-in turned off. User will need to log in again.",
	})
}

// HandleDeletionImpact returns the per-table row counts that would be deleted
// alongside the user.
func (h *AdminUsersHandler) HandleDeletionImpact(c *echo.Context) error {
	id := c.Param("id")
	ctx := c.Request().Context()

	user, err := h.loadUser(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.UserNotFound).InErrorField()
		}
		logDBError(ctx, "admin deletion impact: load", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}

	if id == auth.UserIDFromContext(c) {
		return apierror.New(apierror.CannotDeleteSelf).InErrorField()
	}

	type countQuery struct {
		query string
		args  []any
		dest  *int
	}

	var games, tags, importJobs, exportJobs, syncJobs, syncConfigs, sessions int
	queries := []countQuery{
		{`SELECT COUNT(*) FROM user_games WHERE user_id = ?`, []any{id}, &games},
		{`SELECT COUNT(*) FROM tags WHERE user_id = ?`, []any{id}, &tags},
		{`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = ?`, []any{id, models.JobTypeImport}, &importJobs},
		{`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = ?`, []any{id, models.JobTypeExport}, &exportJobs},
		{`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = ?`, []any{id, models.JobTypeSync}, &syncJobs},
		{`SELECT COUNT(*) FROM user_sync_configs WHERE user_id = ?`, []any{id}, &syncConfigs},
		{`SELECT COUNT(*) FROM user_sessions WHERE user_id = ?`, []any{id}, &sessions},
	}
	for _, q := range queries {
		if err := h.db.QueryRowContext(ctx, q.query, q.args...).Scan(q.dest); err != nil {
			logDBError(ctx, "admin deletion impact: count", err, "query", q.query)
			return apierror.New(apierror.InternalError).InErrorField()
		}
	}

	return c.JSON(http.StatusOK, adminDeletionImpactResponse{
		UserID:           user.ID,
		Username:         user.Username,
		TotalGames:       games,
		TotalTags:        tags,
		TotalImportJobs:  importJobs,
		TotalExportJobs:  exportJobs,
		TotalSyncJobs:    syncJobs,
		TotalSyncConfigs: syncConfigs,
		TotalSessions:    sessions,
		Warning:          "This action cannot be undone. All data listed above will be permanently deleted.",
	})
}

// HandleDelete removes a user in one transaction: the user's Jobs through the
// lifecycle module (which cancels their River jobs), then the user row, whose
// FK ON DELETE CASCADE wipes the other related rows.
func (h *AdminUsersHandler) HandleDelete(c *echo.Context) error {
	id := c.Param("id")
	ctx := c.Request().Context()

	if _, err := h.loadUser(ctx, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.UserNotFound).InErrorField()
		}
		logDBError(ctx, "admin delete user: load", err)
		return apierror.New(apierror.InternalError).InErrorField()
	}

	if id == auth.UserIDFromContext(c) {
		return apierror.New(apierror.CannotDeleteSelf).InErrorField()
	}

	if err := h.db.RunInTx(context.WithoutCancel(ctx), nil, func(ctx context.Context, tx bun.Tx) error {
		if err := h.lc.DeleteForUser(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
		return err
	}); err != nil {
		slog.ErrorContext(ctx, "admin delete user: delete", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError).InErrorField()
	}

	return c.JSON(http.StatusOK, adminSuccessResponse{
		Message: "User and all associated data deleted successfully",
	})
}

// loadUser fetches the full users row for id, returning sql.ErrNoRows when missing.
func (h *AdminUsersHandler) loadUser(ctx context.Context, id string) (*models.User, error) {
	user := &models.User{}
	err := h.db.NewSelect().Model(user).Where("id = ?", id).Scan(ctx)
	return user, err
}
