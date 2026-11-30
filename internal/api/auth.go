package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"

	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/logging"
)

// AuthHandler handles authentication endpoints.
type AuthHandler struct {
	db  *bun.DB
	cfg *config.Config
}

// NewAuthHandler returns a new AuthHandler.
func NewAuthHandler(db *bun.DB, cfg *config.Config) *AuthHandler {
	return &AuthHandler{db: db, cfg: cfg}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type messageResponse struct {
	Message string `json:"message"`
}

// issueSession creates a session row and returns the raw session ID.
// Always uses context.Background() so client disconnect cannot abort the DB write.
func issueSession(db *bun.DB, expireDays int, userID, userAgent, ip string) (string, error) {
	sessionID, err := auth.GenerateSessionID()
	if err != nil {
		return "", fmt.Errorf("issueSession: %w", err)
	}
	var uaVal, ipVal any
	if userAgent != "" {
		uaVal = userAgent
	}
	if ip != "" {
		ipVal = ip
	}
	expiresAt := time.Now().Add(time.Duration(expireDays) * 24 * time.Hour)
	_, err = db.ExecContext(context.Background(),
		`INSERT INTO user_sessions (id, user_id, session_id_hash, user_agent, ip_address, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		uuid.NewString(),
		userID,
		auth.HashToken(sessionID),
		uaVal,
		ipVal,
		expiresAt,
	)
	if err != nil {
		return "", fmt.Errorf("issueSession: insert: %w", err)
	}
	return sessionID, nil
}

// meResponse is returned by login, GET /api/auth/me, and setup.
type meResponse struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	IsAdmin   bool      `json:"is_admin"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

func loadMeResponse(ctx context.Context, db *bun.DB, userID string) (*meResponse, error) {
	var resp meResponse
	err := db.QueryRowContext(ctx,
		`SELECT id, username, is_admin, is_active, created_at
		 FROM users WHERE id = ?`,
		userID,
	).Scan(&resp.ID, &resp.Username, &resp.IsAdmin, &resp.IsActive, &resp.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// HandleLogin handles POST /api/auth/login.
func (h *AuthHandler) HandleLogin(c *echo.Context) error {
	var req loginRequest
	if err := c.Bind(&req); err != nil || req.Username == "" || req.Password == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	var userID, passwordHash string
	var isActive bool
	err := h.db.QueryRowContext(c.Request().Context(),
		"SELECT id, password_hash, is_active FROM users WHERE username = ?",
		req.Username,
	).Scan(&userID, &passwordHash, &isActive)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return echo.NewHTTPError(http.StatusUnauthorized, "incorrect username or password")
		}
		slog.ErrorContext(c.Request().Context(), "login: query user", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "incorrect username or password")
	}
	if !isActive {
		return echo.NewHTTPError(http.StatusUnauthorized, "user account is disabled")
	}

	sessionID, err := issueSession(h.db, h.cfg.SessionExpireDays,
		userID, c.Request().Header.Get("User-Agent"), c.RealIP())
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "login: issue session", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	auth.SetSessionCookie(c, sessionID, h.cfg.SessionExpireDays, h.cfg.SessionCookieSecure)

	resp, err := loadMeResponse(c.Request().Context(), h.db, userID)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "login: load user", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return c.JSON(http.StatusOK, resp)
}

// HandleLogout handles POST /api/auth/logout.
func (h *AuthHandler) HandleLogout(c *echo.Context) error {
	cookie, err := c.Cookie("session_id")
	if err == nil && cookie.Value != "" {
		hash := auth.HashToken(cookie.Value)
		// Background: the session must go even if the client disconnects.
		if _, err := h.db.ExecContext(context.Background(),
			"DELETE FROM user_sessions WHERE session_id_hash = ?", hash,
		); err != nil {
			slog.ErrorContext(c.Request().Context(), "logout: delete session", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		}
	}
	auth.ClearSessionCookie(c, h.cfg.SessionCookieSecure)
	return c.JSON(http.StatusOK, messageResponse{Message: "Successfully logged out"})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// HandleChangePassword handles PUT /api/auth/change-password.
func (h *AuthHandler) HandleChangePassword(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	var req changePasswordRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if req.CurrentPassword == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "current password is required")
	}
	if len(req.NewPassword) < 8 || len(req.NewPassword) > 128 {
		return echo.NewHTTPError(http.StatusBadRequest, "new password must be between 8 and 128 characters")
	}
	if req.CurrentPassword == req.NewPassword {
		return echo.NewHTTPError(http.StatusBadRequest, "new password must be different from current password")
	}

	var storedHash string
	err := h.db.QueryRowContext(c.Request().Context(),
		"SELECT password_hash FROM users WHERE id = ?", userID,
	).Scan(&storedHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
		}
		slog.ErrorContext(c.Request().Context(), "change password: query user", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(req.CurrentPassword)); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "current password is incorrect")
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), auth.BcryptCost)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "change password: bcrypt", logging.KeyErr, err)
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	// Background: the new password must land even if the client disconnects.
	if _, err := h.db.ExecContext(context.Background(),
		"UPDATE users SET password_hash = ?, updated_at = NOW() WHERE id = ?",
		string(newHash), userID,
	); err != nil {
		slog.ErrorContext(c.Request().Context(), "change password: update hash", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	currentHash, _ := c.Get("session_hash").(string)
	// Background: once the password has changed, the other sessions must go
	// even if the client disconnects.
	if _, err := h.db.ExecContext(context.Background(),
		"DELETE FROM user_sessions WHERE user_id = ? AND session_id_hash != ?",
		userID, currentHash,
	); err != nil {
		slog.ErrorContext(c.Request().Context(), "change password: invalidate sessions", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}

	return c.JSON(http.StatusOK, messageResponse{Message: "Password changed successfully."})
}

// HandleGetMe handles GET /api/auth/me.
func (h *AuthHandler) HandleGetMe(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}
	resp, err := loadMeResponse(c.Request().Context(), h.db, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return echo.NewHTTPError(http.StatusUnauthorized, "user not found")
		}
		slog.ErrorContext(c.Request().Context(), "get me: query user", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return c.JSON(http.StatusOK, resp)
}

type usernameAvailabilityResponse struct {
	Available bool   `json:"available"`
	Username  string `json:"username"`
}

// HandleCheckUsername handles GET /api/auth/username/check/:username.
func (h *AuthHandler) HandleCheckUsername(c *echo.Context) error {
	username := c.Param("username")
	if len(username) < 3 || len(username) > 100 {
		return echo.NewHTTPError(http.StatusBadRequest, "username must be between 3 and 100 characters")
	}
	var exists int
	err := h.db.QueryRowContext(c.Request().Context(),
		"SELECT 1 FROM users WHERE username = ? LIMIT 1", username,
	).Scan(&exists)
	available := errors.Is(err, sql.ErrNoRows)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.ErrorContext(c.Request().Context(), "check username: query", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return c.JSON(http.StatusOK, usernameAvailabilityResponse{Available: available, Username: username})
}

type changeUsernameRequest struct {
	NewUsername string `json:"new_username"`
}

// HandleChangeUsername handles PUT /api/auth/username.
func (h *AuthHandler) HandleChangeUsername(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}
	var req changeUsernameRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if len(req.NewUsername) < 3 || len(req.NewUsername) > 100 {
		return echo.NewHTTPError(http.StatusBadRequest, "username must be between 3 and 100 characters")
	}
	var currentUsername string
	err := h.db.QueryRowContext(c.Request().Context(),
		"SELECT username FROM users WHERE id = ?", userID,
	).Scan(&currentUsername)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
		}
		slog.ErrorContext(c.Request().Context(), "change username: query current", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	if req.NewUsername == currentUsername {
		return echo.NewHTTPError(http.StatusBadRequest, "new username must be different from current username")
	}
	var usernameExists int
	err = h.db.QueryRowContext(c.Request().Context(),
		"SELECT 1 FROM users WHERE username = ? LIMIT 1", req.NewUsername,
	).Scan(&usernameExists)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.ErrorContext(c.Request().Context(), "change username: check availability", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	if err == nil {
		return echo.NewHTTPError(http.StatusBadRequest, "username already taken")
	}
	// Background: the rename must land even if the client disconnects.
	if _, err := h.db.ExecContext(context.Background(),
		"UPDATE users SET username = ?, updated_at = NOW() WHERE id = ?",
		req.NewUsername, userID,
	); err != nil {
		slog.ErrorContext(c.Request().Context(), "change username: update", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	resp, err := loadMeResponse(c.Request().Context(), h.db, userID)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "change username: re-query user", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return c.JSON(http.StatusOK, resp)
}

// ─── Session management ───────────────────────────────────────────────────────

type sessionItem struct {
	ID         string     `json:"id"`
	UserAgent  *string    `json:"user_agent"`
	IPAddress  *string    `json:"ip_address"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	IsCurrent  bool       `json:"is_current"`
}

// HandleListSessions handles GET /api/auth/sessions.
func (h *AuthHandler) HandleListSessions(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	currentHash, _ := c.Get("session_hash").(string)

	rows, err := h.db.QueryContext(c.Request().Context(),
		`SELECT id, user_agent, ip_address, created_at, last_used_at, session_id_hash
		 FROM user_sessions WHERE user_id = ? AND expires_at > now() ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "list sessions: query", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	defer func() { _ = rows.Close() }()

	items := []sessionItem{}
	for rows.Next() {
		var item sessionItem
		var hash string
		if err := rows.Scan(&item.ID, &item.UserAgent, &item.IPAddress,
			&item.CreatedAt, &item.LastUsedAt, &hash); err != nil {
			slog.ErrorContext(c.Request().Context(), "list sessions: scan", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
		item.IsCurrent = hash == currentHash
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		slog.ErrorContext(c.Request().Context(), "list sessions: rows.Err", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return c.JSON(http.StatusOK, items)
}

// HandleRevokeSession handles DELETE /api/auth/sessions/:id.
func (h *AuthHandler) HandleRevokeSession(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	sessionRowID := c.Param("id")

	var sessionHash string
	err := h.db.QueryRowContext(c.Request().Context(),
		"SELECT session_id_hash FROM user_sessions WHERE id = ? AND user_id = ?",
		sessionRowID, userID,
	).Scan(&sessionHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return echo.NewHTTPError(http.StatusNotFound, "session not found")
		}
		slog.ErrorContext(c.Request().Context(), "revoke session: query", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	// Background: the revoke must land even if the client disconnects.
	if _, err := h.db.ExecContext(context.Background(),
		"DELETE FROM user_sessions WHERE id = ? AND user_id = ?",
		sessionRowID, userID,
	); err != nil {
		slog.ErrorContext(c.Request().Context(), "revoke session: delete", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	currentHash, _ := c.Get("session_hash").(string)
	if sessionHash == currentHash {
		auth.ClearSessionCookie(c, h.cfg.SessionCookieSecure)
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleRevokeAllOtherSessions handles DELETE /api/auth/sessions.
func (h *AuthHandler) HandleRevokeAllOtherSessions(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	currentHash, _ := c.Get("session_hash").(string)

	// Background: the revoke must land even if the client disconnects.
	if _, err := h.db.ExecContext(context.Background(),
		"DELETE FROM user_sessions WHERE user_id = ? AND session_id_hash != ?",
		userID, currentHash,
	); err != nil {
		slog.ErrorContext(c.Request().Context(), "revoke other sessions: delete", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return c.NoContent(http.StatusNoContent)
}

// ─── API keys ────────────────────────────────────────────────────────────────

type apiKeyItem struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Scopes     string     `json:"scopes"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

type createAPIKeyRequest struct {
	Name      string  `json:"name"`
	Scopes    string  `json:"scopes"`
	ExpiresAt *string `json:"expires_at"`
}

type createAPIKeyResponse struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Scopes    string     `json:"scopes"`
	Key       string     `json:"key"` // raw value, shown exactly once
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// HandleListAPIKeys handles GET /api/auth/api-keys.
func (h *AuthHandler) HandleListAPIKeys(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	rows, err := h.db.QueryContext(c.Request().Context(),
		`SELECT id, name, scopes, last_used_at, created_at, expires_at
		 FROM api_keys WHERE user_id = ? AND revoked_at IS NULL ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "list api keys: query", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	defer func() { _ = rows.Close() }()

	items := []apiKeyItem{}
	for rows.Next() {
		var item apiKeyItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Scopes,
			&item.LastUsedAt, &item.CreatedAt, &item.ExpiresAt); err != nil {
			slog.ErrorContext(c.Request().Context(), "list api keys: scan", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		slog.ErrorContext(c.Request().Context(), "list api keys: rows.Err", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return c.JSON(http.StatusOK, items)
}

// HandleCreateAPIKey handles POST /api/auth/api-keys.
func (h *AuthHandler) HandleCreateAPIKey(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	var req createAPIKeyRequest
	if err := c.Bind(&req); err != nil || req.Name == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "name is required")
	}

	scopes := req.Scopes
	if scopes == "" {
		scopes = "write"
	}
	if scopes != "read" && scopes != "write" {
		return echo.NewHTTPError(http.StatusBadRequest, "scopes must be 'read' or 'write'")
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		parsed, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "expires_at must be RFC3339")
		}
		expiresAt = &parsed
	}

	rawKey, err := auth.GenerateAPIKey()
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "create api key: generate", logging.KeyErr, err)
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	keyID := uuid.NewString()
	now := time.Now()
	// Background: the insert must not be cut off by a client disconnect.
	if _, err := h.db.ExecContext(context.Background(),
		`INSERT INTO api_keys (id, user_id, name, key_hash, scopes, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		keyID, userID, req.Name, auth.HashToken(rawKey), scopes, now, expiresAt,
	); err != nil {
		slog.ErrorContext(c.Request().Context(), "create api key: insert", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	return c.JSON(http.StatusOK, createAPIKeyResponse{
		ID:        keyID,
		Name:      req.Name,
		Scopes:    scopes,
		Key:       rawKey,
		CreatedAt: now,
		ExpiresAt: expiresAt,
	})
}

// HandleRevokeAPIKey handles DELETE /api/auth/api-keys/:id.
func (h *AuthHandler) HandleRevokeAPIKey(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	keyID := c.Param("id")

	// Background: the revoke must land even if the client disconnects.
	result, err := h.db.ExecContext(context.Background(),
		"UPDATE api_keys SET revoked_at = now() WHERE id = ? AND user_id = ? AND revoked_at IS NULL",
		keyID, userID,
	)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "revoke api key: update", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	affected, err := result.RowsAffected()
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "revoke api key: rows affected", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	if affected == 0 {
		return echo.NewHTTPError(http.StatusNotFound, "api key not found")
	}
	return c.NoContent(http.StatusNoContent)
}
