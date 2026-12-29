package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/loginlimit"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/twofactor"
)

// AuthHandler handles authentication endpoints.
type AuthHandler struct {
	db  *bun.DB
	cfg *config.Config
	tf  *twofactor.Service
	// noUserHash is checked against the password when no user has the
	// submitted username, so that answer takes as long as a wrong password.
	noUserHash []byte
}

// NewAuthHandler returns a new AuthHandler.
func NewAuthHandler(db *bun.DB, cfg *config.Config, encrypter *crypto.Encrypter) *AuthHandler {
	h := &AuthHandler{db: db, cfg: cfg, tf: twofactor.New(db, encrypter)}
	hash, err := bcrypt.GenerateFromPassword([]byte("no user has this username"), auth.BcryptCost)
	if err != nil {
		// Only an out-of-range cost fails; login then answers an unknown
		// username faster than a wrong password.
		slog.Warn("auth: hash for unknown usernames", logging.KeyErr, err, logging.Cat(logging.CategoryAuth))
	}
	h.noUserHash = hash
	return h
}

// usernameError is the error to answer with when auth.CheckUsername refused
// a username with err. err must not be nil.
func usernameError(err error) *apierror.Error {
	if errors.Is(err, auth.ErrUsernameRequired) {
		return apierror.New(apierror.UsernameRequired)
	}
	return apierror.New(apierror.UsernameLength,
		apierror.P("min", auth.MinUsernameLen), apierror.P("max", auth.MaxUsernameLen))
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type messageResponse struct {
	Message string `json:"message"`
}

// issueSession creates a session row and returns the raw session ID. The
// insert runs without ctx's cancellation, so a client disconnect cannot abort
// it.
func issueSession(ctx context.Context, db bun.IDB, expireDays int, userID, userAgent, ip string) (string, error) {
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
	_, err = db.ExecContext(context.WithoutCancel(ctx),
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

// meResponse is returned by login and its second step, GET /api/auth/me, and setup.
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

// loginCodeRequiredResponse is login's answer to the right password of a user
// with Two-factor sign-in: no session yet, but the pending login to finish at
// POST /api/auth/login/code.
type loginCodeRequiredResponse struct {
	TwoFactorRequired bool   `json:"two_factor_required"`
	PendingToken      string `json:"pending_token"`
}

// HandleLogin handles POST /api/auth/login.
func (h *AuthHandler) HandleLogin(c *echo.Context) error {
	var req loginRequest
	if err := c.Bind(&req); err != nil || req.Username == "" || req.Password == "" {
		return apierror.New(apierror.InvalidRequestBody)
	}

	ctx := c.Request().Context()
	addr := c.RealIP()
	if err := h.countLoginAttempt(c, addr, req.Username); err != nil {
		return err
	}
	// The attempt is counted as a failure; any answer but a wrong password
	// takes it back.
	wrongPassword := false
	defer func() {
		if !wrongPassword {
			h.forgiveLoginAttempt(ctx, addr, req.Username)
		}
	}()

	var userID, passwordHash string
	var isActive bool
	err := h.db.QueryRowContext(ctx,
		"SELECT id, password_hash, is_active FROM users WHERE username = ?",
		req.Username,
	).Scan(&userID, &passwordHash, &isActive)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			_ = bcrypt.CompareHashAndPassword(h.noUserHash, []byte(req.Password)) //nolint:errcheck // only spends the time a wrong password takes
			wrongPassword = true
			return apierror.New(apierror.InvalidCredentials)
		}
		return dbError(ctx, "login: query user", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		wrongPassword = true
		return apierror.New(apierror.InvalidCredentials)
	}
	if !isActive {
		return apierror.New(apierror.AccountDisabled)
	}

	var sessionID string
	pendingToken, err := h.tf.BeginLogin(ctx, userID, passwordHash, func(ctx context.Context, tx bun.Tx) (err error) {
		sessionID, err = h.newSession(ctx, tx, c, userID)
		return err
	})
	if errors.Is(err, twofactor.ErrCredentialsChanged) {
		return apierror.New(apierror.InvalidCredentials)
	}
	if err != nil {
		slog.ErrorContext(ctx, "login: begin", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError)
	}
	if pendingToken != "" {
		return c.JSON(http.StatusOK, loginCodeRequiredResponse{TwoFactorRequired: true, PendingToken: pendingToken})
	}
	return h.signedIn(c, sessionID, userID)
}

type loginCodeRequest struct {
	PendingToken string `json:"pending_token"`
	Code         string `json:"code"`
}

// HandleLoginCode handles POST /api/auth/login/code, the second step of
// signing in with Two-factor sign-in on. A wrong code counts against the login
// limit as a wrong password does.
func (h *AuthHandler) HandleLoginCode(c *echo.Context) error {
	var req loginCodeRequest
	if err := c.Bind(&req); err != nil || req.PendingToken == "" || req.Code == "" {
		return apierror.New(apierror.InvalidRequestBody)
	}
	ctx := c.Request().Context()
	username, err := h.tf.PendingLoginUsername(ctx, req.PendingToken)
	if errors.Is(err, twofactor.ErrNoPendingLogin) {
		return apierror.New(apierror.PendingLoginExpired)
	}
	if err != nil {
		return dbError(ctx, "login code: find pending login", err)
	}
	addr := c.RealIP()
	if err := h.countLoginAttempt(c, addr, username); err != nil {
		return err
	}

	var sessionID, userID string
	err = h.tf.FinishLogin(ctx, req.PendingToken, req.Code, func(ctx context.Context, tx bun.Tx, id string) (err error) {
		userID = id
		sessionID, err = h.newSession(ctx, tx, c, id)
		return err
	})
	if errors.Is(err, twofactor.ErrWrongCode) {
		return apierror.New(apierror.SignInCodeIncorrect)
	}
	h.forgiveLoginAttempt(ctx, addr, username)
	if err != nil {
		return twoFactorError(c, "login code", err)
	}
	return h.signedIn(c, sessionID, userID)
}

// newSession writes a session for the client of c and returns its raw ID.
func (h *AuthHandler) newSession(ctx context.Context, tx bun.Tx, c *echo.Context, userID string) (string, error) {
	return issueSession(ctx, tx, h.cfg.SessionExpireDays, userID, c.Request().Header.Get("User-Agent"), c.RealIP())
}

// signedIn answers a completed sign-in: the session cookie and the user.
func (h *AuthHandler) signedIn(c *echo.Context, sessionID, userID string) error {
	auth.SetSessionCookie(c, sessionID, h.cfg.SessionExpireDays, h.cfg.SessionCookieSecure)
	resp, err := loadMeResponse(c.Request().Context(), h.db, userID)
	if err != nil {
		return dbError(c.Request().Context(), "login: load user", err)
	}
	return c.JSON(http.StatusOK, resp)
}

// countLoginAttempt counts an attempt against the login limit as a failure,
// before its password or code is checked, and returns the error to answer with
// when the limit refuses it.
func (h *AuthHandler) countLoginAttempt(c *echo.Context, addr, username string) error {
	ctx := c.Request().Context()
	wait, err := loginlimit.Begin(ctx, h.db, addr, username)
	if err != nil {
		return dbError(ctx, "login: count attempt", err)
	}
	if wait > 0 {
		return retryLater(c, apierror.TooManyLoginAttempts, wait)
	}
	return nil
}

// retryLater is a 429 of the given code, with how long to wait.
func retryLater(c *echo.Context, code apierror.Code, wait time.Duration) error {
	c.Response().Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	return apierror.New(code, apierror.P("minutes", int(math.Ceil(wait.Minutes()))))
}

// forgiveLoginAttempt takes back the count of a login attempt that was not a
// wrong password or code. A failure to take it back is logged; the answer stands.
func (h *AuthHandler) forgiveLoginAttempt(ctx context.Context, addr, username string) {
	if err := loginlimit.Forgive(context.WithoutCancel(ctx), h.db, addr, username); err != nil {
		slog.WarnContext(ctx, "login: take back attempt count", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
}

// logoutRequest is the optional body of a logout. PushEndpoint is the push
// subscription endpoint of the browser logging out, when push is on in it.
type logoutRequest struct {
	PushEndpoint string `json:"push_endpoint"`
}

// HandleLogout handles POST /api/auth/logout. Logging out in a browser turns
// push off there: the push channel of the endpoint the body names is deleted
// when it is the user's.
func (h *AuthHandler) HandleLogout(c *echo.Context) error {
	var req logoutRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	if req.PushEndpoint != "" {
		if err := notify.DeletePushChannelByEndpoint(context.WithoutCancel(c.Request().Context()), h.db,
			auth.UserIDFromContext(c), req.PushEndpoint); err != nil {
			slog.ErrorContext(c.Request().Context(), "logout: delete push channel", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		}
	}
	cookie, err := c.Cookie("session_id")
	if err == nil && cookie.Value != "" {
		hash := auth.HashToken(cookie.Value)
		if _, err := h.db.ExecContext(context.WithoutCancel(c.Request().Context()),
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
	// RevokeAPIKeys also revokes all of the user's API keys, for when someone
	// else may have had access to the account. Off by default.
	RevokeAPIKeys bool `json:"revoke_api_keys"`
}

// HandleChangePassword handles PUT /api/auth/change-password.
func (h *AuthHandler) HandleChangePassword(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	var req changePasswordRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	if req.CurrentPassword == "" {
		return apierror.New(apierror.CurrentPasswordRequired)
	}
	if err := auth.CheckPasswordLen(req.NewPassword); err != nil {
		return apierror.New(apierror.PasswordLength, apierror.P("min", auth.MinPasswordLen), apierror.P("max", auth.MaxPasswordLen))
	}
	if req.CurrentPassword == req.NewPassword {
		return apierror.New(apierror.PasswordUnchanged)
	}

	if err := h.checkCurrentPassword(c, userID, req.CurrentPassword); err != nil {
		return err
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), auth.BcryptCost)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "change password: bcrypt", logging.KeyErr, err)
		return apierror.New(apierror.InternalError)
	}
	err = h.db.RunInTx(context.WithoutCancel(c.Request().Context()), nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"UPDATE users SET password_hash = ?, updated_at = NOW() WHERE id = ?",
			string(newHash), userID,
		); err != nil {
			return fmt.Errorf("update hash: %w", err)
		}
		if err := twofactor.VoidPendingLogins(ctx, tx, userID); err != nil {
			return err
		}
		if req.RevokeAPIKeys {
			if err := revokeAllAPIKeys(ctx, tx, userID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "change password", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError)
	}

	currentHash, _ := c.Get("session_hash").(string)
	if err := deleteOtherSessions(context.WithoutCancel(c.Request().Context()), h.db, userID, currentHash); err != nil {
		slog.ErrorContext(c.Request().Context(), "change password: invalidate sessions", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}

	return c.JSON(http.StatusOK, messageResponse{Message: "Password changed successfully."})
}

// checkCurrentPassword returns the error to answer with unless password is the
// user's own.
func (h *AuthHandler) checkCurrentPassword(c *echo.Context, userID, password string) error {
	if password == "" {
		return apierror.New(apierror.CurrentPasswordRequired)
	}
	var storedHash string
	err := h.db.QueryRowContext(c.Request().Context(),
		"SELECT password_hash FROM users WHERE id = ?", userID,
	).Scan(&storedHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.Unauthorized)
		}
		return dbError(c.Request().Context(), "check current password: query user", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(password)); err != nil {
		return apierror.New(apierror.CurrentPasswordIncorrect)
	}
	return nil
}

// deleteOtherSessions signs userID out everywhere but in the session whose hash
// is currentHash.
func deleteOtherSessions(ctx context.Context, db bun.IDB, userID, currentHash string) error {
	if _, err := db.NewRaw(
		"DELETE FROM user_sessions WHERE user_id = ? AND session_id_hash != ?", userID, currentHash,
	).Exec(ctx); err != nil {
		return fmt.Errorf("delete other sessions: %w", err)
	}
	return nil
}

// revokeAllAPIKeys revokes every API key of userID that is not revoked yet.
func revokeAllAPIKeys(ctx context.Context, db bun.IDB, userID string) error {
	if _, err := db.NewRaw(
		"UPDATE api_keys SET revoked_at = now() WHERE user_id = ? AND revoked_at IS NULL", userID,
	).Exec(ctx); err != nil {
		return fmt.Errorf("revoke api keys: %w", err)
	}
	return nil
}

// HandleGetMe handles GET /api/auth/me.
func (h *AuthHandler) HandleGetMe(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	resp, err := loadMeResponse(c.Request().Context(), h.db, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.SessionUserGone)
		}
		return dbError(c.Request().Context(), "get me: query user", err)
	}
	return c.JSON(http.StatusOK, resp)
}

type usernameAvailabilityResponse struct {
	Available bool   `json:"available"`
	Username  string `json:"username"`
}

// HandleCheckUsername handles GET /api/auth/username/check/:username.
func (h *AuthHandler) HandleCheckUsername(c *echo.Context) error {
	username, err := auth.CheckUsername(c.Param("username"))
	if err != nil {
		return usernameError(err)
	}
	var exists int
	err = h.db.QueryRowContext(c.Request().Context(),
		"SELECT 1 FROM users WHERE username = ? LIMIT 1", username,
	).Scan(&exists)
	available := errors.Is(err, sql.ErrNoRows)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return dbError(c.Request().Context(), "check username: query", err)
	}
	return c.JSON(http.StatusOK, usernameAvailabilityResponse{Available: available, Username: username})
}

type changeUsernameRequest struct {
	NewUsername string `json:"new_username"`
}

// HandleChangeUsername handles PUT /api/auth/username.
func (h *AuthHandler) HandleChangeUsername(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	var req changeUsernameRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	// The length rule waits until the name is known to differ from the
	// current one, so an unchanged name answers username_unchanged.
	newUsername, checkErr := auth.CheckUsername(req.NewUsername)
	if errors.Is(checkErr, auth.ErrUsernameRequired) {
		return usernameError(checkErr)
	}
	var currentUsername string
	err := h.db.QueryRowContext(c.Request().Context(),
		"SELECT username FROM users WHERE id = ?", userID,
	).Scan(&currentUsername)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.Unauthorized)
		}
		return dbError(c.Request().Context(), "change username: query current", err)
	}
	if newUsername == currentUsername {
		return apierror.New(apierror.UsernameUnchanged)
	}
	if checkErr != nil {
		return usernameError(checkErr)
	}
	var usernameExists int
	err = h.db.QueryRowContext(c.Request().Context(),
		"SELECT 1 FROM users WHERE username = ? LIMIT 1", newUsername,
	).Scan(&usernameExists)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return dbError(c.Request().Context(), "change username: check availability", err)
	}
	if err == nil {
		return apierror.New(apierror.UsernameTaken)
	}
	if _, err := h.db.ExecContext(context.WithoutCancel(c.Request().Context()),
		"UPDATE users SET username = ?, updated_at = NOW() WHERE id = ?",
		newUsername, userID,
	); err != nil {
		slog.ErrorContext(c.Request().Context(), "change username: update", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError)
	}
	resp, err := loadMeResponse(c.Request().Context(), h.db, userID)
	if err != nil {
		return dbError(c.Request().Context(), "change username: re-query user", err)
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
		return dbError(c.Request().Context(), "list sessions: query", err)
	}
	defer func() { _ = rows.Close() }()

	items := []sessionItem{}
	for rows.Next() {
		var item sessionItem
		var hash string
		if err := rows.Scan(&item.ID, &item.UserAgent, &item.IPAddress,
			&item.CreatedAt, &item.LastUsedAt, &hash); err != nil {
			return dbError(c.Request().Context(), "list sessions: scan", err)
		}
		item.IsCurrent = hash == currentHash
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return dbError(c.Request().Context(), "list sessions: rows.Err", err)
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
			return apierror.New(apierror.SessionNotFound)
		}
		return dbError(c.Request().Context(), "revoke session: query", err)
	}

	if _, err := h.db.ExecContext(context.WithoutCancel(c.Request().Context()),
		"DELETE FROM user_sessions WHERE id = ? AND user_id = ?",
		sessionRowID, userID,
	); err != nil {
		slog.ErrorContext(c.Request().Context(), "revoke session: delete", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError)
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

	if err := deleteOtherSessions(context.WithoutCancel(c.Request().Context()), h.db, userID, currentHash); err != nil {
		slog.ErrorContext(c.Request().Context(), "revoke other sessions: delete", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError)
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
		return dbError(c.Request().Context(), "list api keys: query", err)
	}
	defer func() { _ = rows.Close() }()

	items := []apiKeyItem{}
	for rows.Next() {
		var item apiKeyItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Scopes,
			&item.LastUsedAt, &item.CreatedAt, &item.ExpiresAt); err != nil {
			return dbError(c.Request().Context(), "list api keys: scan", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return dbError(c.Request().Context(), "list api keys: rows.Err", err)
	}
	return c.JSON(http.StatusOK, items)
}

// HandleCreateAPIKey handles POST /api/auth/api-keys.
func (h *AuthHandler) HandleCreateAPIKey(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	var req createAPIKeyRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	if req.Name == "" {
		return apierror.New(apierror.NameRequired)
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
		return apierror.New(apierror.InternalError)
	}

	keyID := uuid.NewString()
	now := time.Now()
	if _, err := h.db.ExecContext(context.WithoutCancel(c.Request().Context()),
		`INSERT INTO api_keys (id, user_id, name, key_hash, scopes, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		keyID, userID, req.Name, auth.HashToken(rawKey), scopes, now, expiresAt,
	); err != nil {
		slog.ErrorContext(c.Request().Context(), "create api key: insert", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError)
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

	result, err := h.db.ExecContext(context.WithoutCancel(c.Request().Context()),
		"UPDATE api_keys SET revoked_at = now() WHERE id = ? AND user_id = ? AND revoked_at IS NULL",
		keyID, userID,
	)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "revoke api key: update", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "revoke api key: rows affected", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return apierror.New(apierror.InternalError)
	}
	if affected == 0 {
		return apierror.New(apierror.APIKeyNotFound)
	}
	return c.NoContent(http.StatusNoContent)
}
