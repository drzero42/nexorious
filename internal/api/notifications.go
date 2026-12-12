package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/notify"
)

// NotificationsHandler serves notification channel + subscription endpoints.
type NotificationsHandler struct {
	db        *bun.DB
	encrypter *crypto.Encrypter
	sender    notify.Sender
}

// NewNotificationsHandler constructs a NotificationsHandler.
func NewNotificationsHandler(db *bun.DB, encrypter *crypto.Encrypter, sender notify.Sender) *NotificationsHandler {
	return &NotificationsHandler{db: db, encrypter: encrypter, sender: sender}
}

// channelResponse is the public shape of a notification channel. It deliberately
// never includes the (encrypted) Shoutrrr URL — the secret must not leak.
type channelResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type createChannelRequest struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type updateChannelRequest struct {
	Name *string `json:"name"`
	URL  *string `json:"url"`
}

// HandleListChannels handles GET /api/notifications/channels.
func (h *NotificationsHandler) HandleListChannels(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	var rows []channelResponse
	if err := h.db.NewRaw(
		`SELECT id, name, created_at FROM notification_channels WHERE user_id = ? ORDER BY created_at`, userID,
	).Scan(c.Request().Context(), &rows); err != nil {
		return dbError(c.Request().Context(), "notifications: list channels", err)
	}
	if rows == nil {
		rows = []channelResponse{}
	}
	return c.JSON(http.StatusOK, rows)
}

// HandleCreateChannel handles POST /api/notifications/channels.
func (h *NotificationsHandler) HandleCreateChannel(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	var req createChannelRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	name, err := validateName(req.Name, 0)
	if err != nil {
		return err
	}
	req.Name = name
	req.URL = strings.TrimSpace(req.URL)
	if req.URL == "" {
		return apierror.New(apierror.URLRequired)
	}
	if err := notify.CheckService(req.URL); err != nil {
		return apierror.New(apierror.NotificationServiceNotSupported)
	}
	ciphertext, err := h.encrypter.Encrypt([]byte(req.URL))
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "notifications: encrypt channel url failed", logging.KeyErr, err)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to encrypt url")
	}
	id := uuid.NewString()
	var out channelResponse
	err = h.db.NewRaw(
		`INSERT INTO notification_channels (id, user_id, name, encrypted_url, created_at)
		 VALUES (?, ?, ?, ?, now())
		 RETURNING id, name, created_at`,
		id, userID, req.Name, ciphertext,
	).Scan(context.WithoutCancel(c.Request().Context()), &out)
	if err != nil {
		if db.IsUniqueViolation(err) {
			return apierror.New(apierror.ChannelNameTaken)
		}
		return dbWriteError(c.Request().Context(), "failed to create channel", "notifications: create channel failed", err)
	}
	return c.JSON(http.StatusCreated, out)
}

// HandleUpdateChannel handles PATCH /api/notifications/channels/:id.
func (h *NotificationsHandler) HandleUpdateChannel(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	id := c.Param("id")
	var req updateChannelRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	setClauses := []string{}
	args := []any{}
	if req.Name != nil {
		name, err := validateName(*req.Name, 0)
		if err != nil {
			return err
		}
		setClauses = append(setClauses, "name = ?")
		args = append(args, name)
	}
	if req.URL != nil {
		url := strings.TrimSpace(*req.URL)
		if url == "" {
			return apierror.New(apierror.URLEmpty)
		}
		if err := notify.CheckService(url); err != nil {
			return apierror.New(apierror.NotificationServiceNotSupported)
		}
		ct, err := h.encrypter.Encrypt([]byte(url))
		if err != nil {
			slog.ErrorContext(c.Request().Context(), "notifications: encrypt channel url failed", logging.KeyErr, err)
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to encrypt url")
		}
		setClauses = append(setClauses, "encrypted_url = ?")
		args = append(args, ct)
	}
	if len(setClauses) == 0 {
		return errNoFieldsToUpdate()
	}
	args = append(args, id, userID)
	query := `UPDATE notification_channels SET ` + strings.Join(setClauses, ", ") +
		` WHERE id = ? AND user_id = ? RETURNING id, name, created_at`
	var out channelResponse
	err := h.db.NewRaw(query, args...).Scan(context.WithoutCancel(c.Request().Context()), &out)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.NotFound)
		}
		if db.IsUniqueViolation(err) {
			return apierror.New(apierror.ChannelNameTaken)
		}
		return dbWriteError(c.Request().Context(), "failed to update channel", "notifications: update channel failed", err)
	}
	return c.JSON(http.StatusOK, out)
}

// HandleDeleteChannel handles DELETE /api/notifications/channels/:id.
func (h *NotificationsHandler) HandleDeleteChannel(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	id := c.Param("id")
	res, err := h.db.NewRaw(
		`DELETE FROM notification_channels WHERE id = ? AND user_id = ?`, id, userID,
	).Exec(context.WithoutCancel(c.Request().Context()))
	if err != nil {
		return dbWriteError(c.Request().Context(), "failed to delete channel", "notifications: delete channel failed", err)
	}
	rows, err := res.RowsAffected()
	if err != nil || rows == 0 {
		return apierror.New(apierror.NotFound)
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleTestChannel handles POST /api/notifications/channels/:id/test.
// It performs a synchronous test send via the channel's decrypted URL, in the
// language named by the lang query parameter (English when it is absent).
func (h *NotificationsHandler) HandleTestChannel(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	id := c.Param("id")
	var encURL string
	err := h.db.NewRaw(
		`SELECT encrypted_url FROM notification_channels WHERE id = ? AND user_id = ?`, id, userID,
	).Scan(c.Request().Context(), &encURL)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.NotFound)
		}
		return dbError(c.Request().Context(), "notifications: load channel", err)
	}
	plain, err := h.encrypter.Decrypt(encURL)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "notifications: decrypt channel url failed", logging.KeyErr, err, logging.Cat(logging.CategoryConfig))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to decrypt channel url")
	}
	title, body := notify.TestNotification(c.QueryParam("lang"))
	if err := h.sender.Send(c.Request().Context(), string(plain), title, body); err != nil {
		return testSendError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// testSendError is the answer to a failed test send: its own code when the
// destination policy refused the address or the channel's service is not
// supported, the send's scrubbed reason otherwise.
func testSendError(err error) error {
	if errors.Is(err, notify.ErrDestinationBlocked) {
		return apierror.New(apierror.NotificationDestinationBlocked)
	}
	if errors.Is(err, notify.ErrServiceNotSupported) {
		return apierror.New(apierror.NotificationServiceNotSupported)
	}
	return apierror.New(apierror.TestSendFailed, apierror.P("error", err.Error()))
}

type testURLRequest struct {
	URL string `json:"url"`
}

// HandleTestURL handles POST /api/notifications/test.
// It sends a test notification to a URL provided in the request body (no save,
// no encryption needed — it's the user's own URL being tried out), in the
// language named by the lang query parameter (English when it is absent).
func (h *NotificationsHandler) HandleTestURL(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	var req testURLRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	req.URL = strings.TrimSpace(req.URL)
	if req.URL == "" {
		return apierror.New(apierror.URLRequired)
	}
	if err := notify.CheckService(req.URL); err != nil {
		return apierror.New(apierror.NotificationServiceNotSupported)
	}
	title, body := notify.TestNotification(c.QueryParam("lang"))
	if err := h.sender.Send(c.Request().Context(), req.URL, title, body); err != nil {
		return testSendError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleListEventTypes handles GET /api/notifications/event-types.
// Admin-scoped event types are only returned to admins.
func (h *NotificationsHandler) HandleListEventTypes(c *echo.Context) error {
	if auth.UserIDFromContext(c) == "" {
		return apierror.New(apierror.Unauthorized)
	}
	isAdmin := auth.IsAdminFromContext(c)
	out := []notify.EventTypeMeta{}
	for _, m := range notify.Registry() {
		if m.Scope == notify.ScopeAdmin && !isAdmin {
			continue
		}
		out = append(out, m)
	}
	return c.JSON(http.StatusOK, out)
}

// HandleListSubscriptions handles GET /api/notifications/subscriptions.
func (h *NotificationsHandler) HandleListSubscriptions(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	var types []string
	if err := h.db.NewRaw(
		`SELECT event_type FROM notification_subscriptions WHERE user_id = ? ORDER BY event_type`, userID,
	).Scan(c.Request().Context(), &types); err != nil {
		return dbError(c.Request().Context(), "notifications: list subscriptions", err)
	}
	if types == nil {
		types = []string{}
	}
	return c.JSON(http.StatusOK, map[string][]string{"event_types": types})
}

type putSubscriptionsRequest struct {
	EventTypes []string `json:"event_types"`
}

// HandlePutSubscriptions handles PUT /api/notifications/subscriptions.
// It fully replaces the user's subscription set. Admin-scoped event types are
// rejected for non-admin users.
func (h *NotificationsHandler) HandlePutSubscriptions(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	isAdmin := auth.IsAdminFromContext(c)
	var req putSubscriptionsRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	seen := map[string]bool{}
	clean := []string{}
	for _, t := range req.EventTypes {
		if !notify.IsKnownType(t) {
			return echo.NewHTTPError(http.StatusBadRequest, "unknown event type: "+t)
		}
		if notify.IsAdminType(t) && !isAdmin {
			return echo.NewHTTPError(http.StatusBadRequest, "not permitted to subscribe to "+t)
		}
		if !seen[t] {
			seen[t] = true
			clean = append(clean, t)
		}
	}
	ctx := context.WithoutCancel(c.Request().Context())
	err := h.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewRaw(`DELETE FROM notification_subscriptions WHERE user_id = ?`, userID).Exec(ctx); err != nil {
			return err
		}
		for _, t := range clean {
			if _, err := tx.NewRaw(
				`INSERT INTO notification_subscriptions (user_id, event_type, created_at) VALUES (?, ?, now())`,
				userID, t,
			).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return dbWriteError(c.Request().Context(), "failed to update subscriptions", "notifications: replace subscriptions failed", err)
	}
	return c.JSON(http.StatusOK, map[string][]string{"event_types": clean})
}

// HandleResetSubscriptions handles POST /api/notifications/subscriptions/reset.
// It destructively resets the user's subscriptions to the registry defaults.
func (h *NotificationsHandler) HandleResetSubscriptions(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	ctx := context.WithoutCancel(c.Request().Context())
	isAdmin := auth.IsAdminFromContext(c)
	err := h.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewRaw(`DELETE FROM notification_subscriptions WHERE user_id = ?`, userID).Exec(ctx); err != nil {
			return err
		}
		return notify.SeedDefaultSubscriptions(ctx, tx, userID, isAdmin)
	})
	if err != nil {
		return dbWriteError(c.Request().Context(), "failed to reset subscriptions", "notifications: reset subscriptions failed", err)
	}
	return h.HandleListSubscriptions(c)
}
