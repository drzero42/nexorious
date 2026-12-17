package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/notify"
)

// PushChannelsHandler serves the push channel endpoints: a browser's push
// subscription stored as a channel, and the server's public VAPID key the
// browser subscribes with.
type PushChannelsHandler struct {
	db     *bun.DB
	sender notify.PushSender
	keys   *notify.VAPIDStore
}

// NewPushChannelsHandler constructs a PushChannelsHandler.
func NewPushChannelsHandler(db *bun.DB, sender notify.PushSender, keys *notify.VAPIDStore) *PushChannelsHandler {
	return &PushChannelsHandler{db: db, sender: sender, keys: keys}
}

// pushChannelResponse is the public shape of a push channel. The endpoint and
// keys are never returned.
type pushChannelResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

func toPushChannelResponse(ch models.PushChannel) pushChannelResponse {
	return pushChannelResponse{ID: ch.ID, Name: ch.Name, CreatedAt: ch.CreatedAt}
}

// subscribePushRequest is a browser's PushSubscription as its toJSON gives it.
type subscribePushRequest struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// HandleGetKey handles GET /api/notifications/push/key.
func (h *PushChannelsHandler) HandleGetKey(c *echo.Context) error {
	keys, err := h.keys.Keys(c.Request().Context())
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "push: load VAPID keys", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load the push key")
	}
	return c.JSON(http.StatusOK, map[string]string{"public_key": keys.Public})
}

// HandleList handles GET /api/notifications/push/channels.
func (h *PushChannelsHandler) HandleList(c *echo.Context) error {
	channels, err := notify.ListPushChannels(c.Request().Context(), h.db, auth.UserIDFromContext(c))
	if err != nil {
		return dbError(c.Request().Context(), "push: list channels", err)
	}
	out := make([]pushChannelResponse, len(channels))
	for i, ch := range channels {
		out[i] = toPushChannelResponse(ch)
	}
	return c.JSON(http.StatusOK, out)
}

// HandleSubscribe handles POST /api/notifications/push/channels: the browser
// the request comes from turned push on. Its channel is named from the
// request's User-Agent.
func (h *PushChannelsHandler) HandleSubscribe(c *echo.Context) error {
	var req subscribePushRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	ch, err := notify.SubscribePush(context.WithoutCancel(c.Request().Context()), h.db,
		auth.UserIDFromContext(c), deviceName(c.Request().UserAgent()),
		notify.PushSubscription{Endpoint: req.Endpoint, P256dh: req.Keys.P256dh, Auth: req.Keys.Auth})
	if err != nil {
		if apiErr, ok := errors.AsType[*apierror.Error](err); ok {
			return apiErr
		}
		return dbWriteError(c.Request().Context(), "failed to turn on push", "push: subscribe failed", err)
	}
	return c.JSON(http.StatusOK, toPushChannelResponse(ch))
}

// HandleRename handles PATCH /api/notifications/push/channels/:id.
func (h *PushChannelsHandler) HandleRename(c *echo.Context) error {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	name, err := validateName(req.Name, 0)
	if err != nil {
		return err
	}
	ch, err := notify.RenamePushChannel(context.WithoutCancel(c.Request().Context()), h.db, auth.UserIDFromContext(c), c.Param("id"), name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.NotFound)
		}
		return dbWriteError(c.Request().Context(), "failed to rename push channel", "push: rename failed", err)
	}
	return c.JSON(http.StatusOK, toPushChannelResponse(ch))
}

// HandleDelete handles DELETE /api/notifications/push/channels/:id.
func (h *PushChannelsHandler) HandleDelete(c *echo.Context) error {
	found, err := notify.DeletePushChannel(context.WithoutCancel(c.Request().Context()), h.db, auth.UserIDFromContext(c), c.Param("id"))
	if err != nil {
		return dbWriteError(c.Request().Context(), "failed to delete push channel", "push: delete failed", err)
	}
	if !found {
		return apierror.New(apierror.NotFound)
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleTest handles POST /api/notifications/push/channels/:id/test. It pushes
// the test notification, in the language the lang query parameter names,
// linking to the notification settings. A browser that no longer accepts
// pushes has its channel deleted.
func (h *PushChannelsHandler) HandleTest(c *echo.Context) error {
	ctx := c.Request().Context()
	userID := auth.UserIDFromContext(c)
	ch, err := notify.GetPushChannel(ctx, h.db, userID, c.Param("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.NotFound)
		}
		return dbError(ctx, "push: load channel", err)
	}
	title, body := notify.TestNotification(c.QueryParam("lang"))
	err = h.sender.Push(ctx, notify.PushSubscription{Endpoint: ch.Endpoint, P256dh: ch.P256dh, Auth: ch.Auth},
		notify.PushMessage{Title: title, Body: body, URL: notify.TestNotificationLink})
	if errors.Is(err, notify.ErrPushGone) {
		if _, derr := notify.DeletePushChannel(context.WithoutCancel(ctx), h.db, userID, ch.ID); derr != nil {
			slog.WarnContext(ctx, "push: delete gone channel", logging.KeyErr, derr, logging.Cat(logging.CategoryDB))
		}
		return apierror.New(apierror.PushChannelGone)
	}
	if err != nil {
		return testSendError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// deviceName names a browser from its User-Agent, as "<browser> on <system>"
// (e.g. "Firefox on Linux"). A part it cannot tell is left out; with neither,
// it is "Browser". The user can rename the channel.
func deviceName(userAgent string) string {
	browser := uaBrowser(userAgent)
	system := uaSystem(userAgent)
	switch {
	case browser != "" && system != "":
		return browser + " on " + system
	case browser != "":
		return browser
	case system != "":
		return "Browser on " + system
	}
	return "Browser"
}

// uaBrowser returns the browser a User-Agent names. Order matters: Edge and
// Opera also claim Chrome, and Chrome claims Safari.
func uaBrowser(ua string) string {
	for _, b := range []struct{ token, name string }{
		{"Edg/", "Edge"},
		{"EdgA/", "Edge"},
		{"EdgiOS/", "Edge"},
		{"OPR/", "Opera"},
		{"SamsungBrowser/", "Samsung Internet"},
		{"Firefox/", "Firefox"},
		{"FxiOS/", "Firefox"},
		{"Chromium/", "Chromium"},
		{"Chrome/", "Chrome"},
		{"CriOS/", "Chrome"},
		{"Safari/", "Safari"},
	} {
		if strings.Contains(ua, b.token) {
			return b.name
		}
	}
	return ""
}

// uaSystem returns the operating system a User-Agent names. Android before
// Linux, which Android's User-Agent also names; iPhone and iPad before macOS,
// whose "Mac OS X" theirs also contain.
func uaSystem(ua string) string {
	for _, s := range []struct{ token, name string }{
		{"Android", "Android"},
		{"iPhone", "iPhone"},
		{"iPad", "iPad"},
		{"CrOS", "ChromeOS"},
		{"Windows", "Windows"},
		{"Macintosh", "macOS"},
		{"Mac OS X", "macOS"},
		{"Linux", "Linux"},
	} {
		if strings.Contains(ua, s.token) {
			return s.name
		}
	}
	return ""
}
