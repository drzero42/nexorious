package notify

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/containrrr/shoutrrr"
	"github.com/containrrr/shoutrrr/pkg/types"
)

// Sender delivers a single rendered notification to one channel URL.
// Implementations must not panic on malformed URLs; return an error instead.
type Sender interface {
	Send(ctx context.Context, url, title, body string) error
}

// ShoutrrrSender is the production Sender backed by github.com/containrrr/shoutrrr.
type ShoutrrrSender struct{}

// NewShoutrrrSender constructs a ShoutrrrSender.
func NewShoutrrrSender() *ShoutrrrSender { return &ShoutrrrSender{} }

// Send delivers body (with title param) to the given Shoutrrr URL.
// ctx is accepted for interface compatibility; shoutrrr v0.8.0 has no context support.
//
// A returned error never carries the channel URL or its credentials: see
// scrubSendError. Callers show it to the user and log it as is.
func (s *ShoutrrrSender) Send(_ context.Context, url, title, body string) error {
	sender, err := shoutrrr.CreateSender(url)
	if err != nil {
		return scrubSendError("notify: create sender", err, url)
	}
	params := types.Params{}
	params.SetTitle(title)
	for _, e := range sender.Send(body, &params) {
		if e != nil {
			return scrubSendError("notify: send", e, url)
		}
	}
	return nil
}

const (
	redactedURL    = "[redacted URL]"
	redactedSecret = "[redacted]"
	// minSecretLen is the shortest piece of a channel URL that is masked in an
	// error. Shorter pieces ("hook", "x") are too likely to match ordinary words.
	minSecretLen = 6
)

// urlInText matches anything shaped like an absolute URL. It stops at a quote,
// so the url.Error form `Post "https://…": dial tcp …` keeps its reason.
var urlInText = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>]+`)

// scrubSendError returns a new error, prefixed with prefix, whose text has every
// URL replaced and every piece of channelURL masked.
//
// shoutrrr flattens its errors to text (Discord wraps with %v, the generic
// webhook with %s), so the text is all there is to clean. The URL in that text
// is often the service's own endpoint rather than channelURL (discord://token@id
// posts to https://discord.com/api/webhooks/id/token), hence the URL pattern; and
// some errors carry a token with no URL around it (Telegram's "invalid telegram
// token …"), hence the masking of channelURL's pieces. The chain is dropped on
// purpose: an unwrapped cause would still hold the raw text.
func scrubSendError(prefix string, err error, channelURL string) error {
	msg := urlInText.ReplaceAllString(err.Error(), redactedURL)
	for _, secret := range channelURLSecrets(channelURL) {
		msg = strings.ReplaceAll(msg, secret, redactedSecret)
	}
	return errors.New(prefix + ": " + msg)
}

// channelURLSecrets returns the pieces of a channel URL that may hold a
// credential (everything after the scheme; user, password, host, path, query
// values, fragment), both whole and split on the separators services use inside
// them, raw and decoded, longest first so a longer piece is masked before a
// piece of it.
func channelURLSecrets(channelURL string) []string {
	// The scheme names the service; several services repeat it as the host
	// (telegram://token@telegram), and it is never a secret.
	scheme, _, _ := strings.Cut(channelURL, "://")
	seen := map[string]bool{}
	add := func(v string) {
		for _, cand := range append([]string{v}, strings.FieldsFunc(v, func(r rune) bool {
			return strings.ContainsRune("/:@,;&=", r)
		})...) {
			if len(cand) >= minSecretLen && !strings.EqualFold(cand, scheme) {
				seen[cand] = true
			}
		}
	}
	u, err := url.Parse(channelURL)
	if err != nil {
		// Unparseable: everything after the scheme may be secret.
		_, rest, _ := strings.Cut(channelURL, "://")
		add(rest)
	} else {
		add(strings.TrimPrefix(channelURL, u.Scheme+"://"))
		if u.User != nil {
			add(u.User.Username())
			p, _ := u.User.Password()
			add(p)
			add(u.User.Username() + ":" + p)
		}
		add(u.Host)
		add(u.Hostname())
		add(u.Path)
		add(u.RawPath)
		add(u.RawQuery)
		for _, vals := range u.Query() {
			for _, v := range vals {
				add(v)
			}
		}
		add(u.Fragment)
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i] < out[j]
	})
	return out
}

// SentMessage is one recorded delivery (test impl).
type SentMessage struct {
	URL   string
	Title string
	Body  string
}

// RecorderSender records sends instead of delivering them (test impl).
type RecorderSender struct {
	mu   sync.Mutex
	sent []SentMessage
	// Err, if set, is returned by every Send (to exercise failure paths).
	Err error
}

// NewRecorderSender constructs a RecorderSender.
func NewRecorderSender() *RecorderSender { return &RecorderSender{} }

// Send records the message and returns r.Err.
func (r *RecorderSender) Send(_ context.Context, url, title, body string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, SentMessage{URL: url, Title: title, Body: body})
	return r.Err
}

// Sent returns a copy of recorded messages.
func (r *RecorderSender) Sent() []SentMessage {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]SentMessage, len(r.sent))
	copy(out, r.sent)
	return out
}
