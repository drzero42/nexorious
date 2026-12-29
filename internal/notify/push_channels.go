package notify

import (
	"context"
	"encoding/base64"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/db/models"
)

// PushSubscription is what a browser hands out when push is turned on in it
// (PushManager.subscribe): the push service's endpoint for the browser, and the
// keys a push to it is encrypted with.
type PushSubscription struct {
	Endpoint string
	P256dh   string
	Auth     string
}

const (
	// maxPushEndpointLen bounds a stored endpoint. Push services hand out
	// endpoints of a few hundred characters.
	maxPushEndpointLen = 2048
	// p256dhLen and authLen are the decoded lengths of a subscription's keys:
	// an uncompressed P-256 point and a 16-byte secret (RFC 8291).
	p256dhLen = 65
	authLen   = 16
)

// validate returns PushSubscriptionInvalid unless s is shaped like a browser's
// subscription.
func (s PushSubscription) validate() error {
	invalid := apierror.New(apierror.PushSubscriptionInvalid)
	if len(s.Endpoint) > maxPushEndpointLen {
		return invalid
	}
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return invalid
	}
	if !decodesTo(s.P256dh, p256dhLen) || !decodesTo(s.Auth, authLen) {
		return invalid
	}
	return nil
}

// decodesTo reports whether key is base64url (padded or not) of n bytes.
func decodesTo(key string, n int) bool {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(key, "="))
	return err == nil && len(b) == n
}

// SubscribePush stores sub, the subscription of the browser whose User-Agent
// is userAgent, as a push channel of userID, and returns it. A new channel is
// named after the browser (deviceName). The endpoint is unique across the
// server: subscribing an endpoint that is already a channel updates that
// channel's keys, keeping its name when userID already owns it (the user may
// have renamed it), and moves it to userID, named after the browser again,
// when another user does.
func SubscribePush(ctx context.Context, db bun.IDB, userID, userAgent string, sub PushSubscription) (models.PushChannel, error) {
	if err := sub.validate(); err != nil {
		return models.PushChannel{}, err
	}
	name := deviceName(userAgent)
	var ch models.PushChannel
	err := db.NewRaw(
		`INSERT INTO push_channels AS pc (id, user_id, name, endpoint, p256dh, auth, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, now(), now())
		 ON CONFLICT (endpoint) DO UPDATE SET
		     name = CASE WHEN pc.user_id = EXCLUDED.user_id THEN pc.name ELSE EXCLUDED.name END,
		     user_id = EXCLUDED.user_id,
		     p256dh = EXCLUDED.p256dh,
		     auth = EXCLUDED.auth,
		     updated_at = now()
		 RETURNING *`,
		uuid.NewString(), userID, name, sub.Endpoint, sub.P256dh, sub.Auth,
	).Scan(ctx, &ch)
	return ch, err
}

// Subscription returns the subscription a push to ch is sent to.
func Subscription(ch models.PushChannel) PushSubscription {
	return PushSubscription{Endpoint: ch.Endpoint, P256dh: ch.P256dh, Auth: ch.Auth}
}

// ListPushChannels returns userID's push channels, oldest first.
func ListPushChannels(ctx context.Context, db bun.IDB, userID string) ([]models.PushChannel, error) {
	channels := []models.PushChannel{}
	err := db.NewSelect().Model(&channels).Where("user_id = ?", userID).Order("created_at", "id").Scan(ctx)
	return channels, err
}

// GetPushChannel returns userID's push channel id; sql.ErrNoRows when userID
// has no such channel.
func GetPushChannel(ctx context.Context, db bun.IDB, userID, id string) (models.PushChannel, error) {
	var ch models.PushChannel
	err := db.NewSelect().Model(&ch).Where("id = ? AND user_id = ?", id, userID).Scan(ctx)
	return ch, err
}

// RenamePushChannel names userID's push channel id name; sql.ErrNoRows when
// userID has no such channel.
func RenamePushChannel(ctx context.Context, db bun.IDB, userID, id, name string) (models.PushChannel, error) {
	var ch models.PushChannel
	err := db.NewRaw(
		`UPDATE push_channels SET name = ?, updated_at = now() WHERE id = ? AND user_id = ? RETURNING *`,
		name, id, userID,
	).Scan(ctx, &ch)
	return ch, err
}

// DeletePushChannel deletes userID's push channel id, and reports whether
// there was one.
func DeletePushChannel(ctx context.Context, db bun.IDB, userID, id string) (bool, error) {
	res, err := db.NewDelete().Model((*models.PushChannel)(nil)).Where("id = ? AND user_id = ?", id, userID).Exec(ctx)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeletePushChannelByEndpoint deletes the push channel of endpoint when userID
// owns it: the browser userID logs out in. A channel another user owns is
// left alone.
func DeletePushChannelByEndpoint(ctx context.Context, db bun.IDB, userID, endpoint string) error {
	_, err := db.NewDelete().Model((*models.PushChannel)(nil)).Where("endpoint = ? AND user_id = ?", endpoint, userID).Exec(ctx)
	return err
}

// DeleteGonePushChannel deletes the channel a push service answered 404 or 410
// for (ErrPushGone). It matches the endpoint the send went to, so a channel the
// browser re-subscribed in the meantime, with a new endpoint, stays.
func DeleteGonePushChannel(ctx context.Context, db bun.IDB, ch models.PushChannel) error {
	_, err := db.NewDelete().Model((*models.PushChannel)(nil)).Where("id = ? AND endpoint = ?", ch.ID, ch.Endpoint).Exec(ctx)
	return err
}
