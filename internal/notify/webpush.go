package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"
	"unicode/utf8"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/drzero42/nexorious/internal/apierror"
)

// PushMessage is what a push notification carries to the service worker: the
// rendered title and body, and the page it opens (Link).
type PushMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

// PushSender delivers one push notification to one browser. As with Sender, a
// returned error carries nothing of the subscription: the API shows it and the
// worker logs it.
type PushSender interface {
	Push(ctx context.Context, sub PushSubscription, msg PushMessage) error
}

// ErrPushGone is the error of a push the push service answered 404 or 410 to:
// the browser's subscription has ended, and its push channel is deleted.
var ErrPushGone = errors.New("notify: the browser no longer accepts push notifications")

const (
	// pushTTL is how long a push service keeps a push for a browser that is
	// offline: a day, after which the news is stale.
	pushTTL = 24 * time.Hour
	// vapidSubject is the contact a push service sees in each push's VAPID
	// claims (RFC 8292). It is the project, not the server's admin: there is no
	// setting.
	vapidSubject = "https://github.com/drzero42/nexorious"
	// maxPushTitleBytes and maxPushBodyBytes keep a push's payload within the
	// 4 KiB a push service accepts, once encrypted and framed.
	maxPushTitleBytes = 200
	maxPushBodyBytes  = 2000
)

// WebPushSender is the production PushSender: Web Push with VAPID. Its
// connections go through the same DestinationPolicy options as a
// ShoutrrrSender's, so a push to a blocked address fails with
// ErrDestinationBlocked before anything is sent there, and a push has the same
// time and response-size limits.
type WebPushSender struct {
	policy  DestinationPolicy
	timeout time.Duration
	keys    func(context.Context) (VAPIDKeys, error)
}

// NewWebPushSender constructs a WebPushSender that refuses the destinations
// policy blocks and signs with the server's VAPID keys from keys.
func NewWebPushSender(policy DestinationPolicy, keys *VAPIDStore) *WebPushSender {
	return &WebPushSender{policy: policy, timeout: sendTimeout, keys: keys.Keys}
}

// Push encrypts msg for sub's browser and sends it to sub's push service, with
// a TTL of pushTTL. A 404 or 410 answer fails with an error matching
// ErrPushGone; a refused connection with one matching ErrDestinationBlocked.
func (s *WebPushSender) Push(ctx context.Context, sub PushSubscription, msg PushMessage) error {
	keys, err := s.keys(ctx)
	if err != nil {
		return fmt.Errorf("notify: load VAPID keys: %w", err)
	}
	msg.Title = truncateUTF8(msg.Title, maxPushTitleBytes)
	msg.Body = truncateUTF8(msg.Body, maxPushBodyBytes)
	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("notify: encode push: %w", err)
	}

	var refused atomic.Bool
	client, ok := s.policy.senderOptions(s.timeout, &refused).HTTPClient.(*http.Client)
	if !ok {
		return errors.New("notify: sender options have no HTTP client")
	}
	defer client.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	res, err := webpush.SendNotificationWithContext(ctx, payload,
		&webpush.Subscription{Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth}},
		&webpush.Options{
			HTTPClient:      client,
			Subscriber:      vapidSubject,
			TTL:             int(pushTTL / time.Second),
			VAPIDPublicKey:  keys.Public,
			VAPIDPrivateKey: keys.Private,
		})
	if err != nil {
		scrubbed := scrubSendError("notify: push", err, sub.Endpoint)
		if refused.Load() {
			return apierror.New(apierror.NotificationDestinationBlocked).Wrap(refusedSendError{scrubbed})
		}
		return scrubbed
	}
	defer res.Body.Close()               //nolint:errcheck // nothing to do about a failed close after the push
	_, _ = io.Copy(io.Discard, res.Body) //nolint:errcheck // drained so the connection can close cleanly; the status is the answer

	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return ErrPushGone
	case res.StatusCode < 200 || res.StatusCode > 299:
		return fmt.Errorf("notify: push service answered %s", res.Status)
	}
	return nil
}

// truncateUTF8 cuts s to at most n bytes, on a rune boundary.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
