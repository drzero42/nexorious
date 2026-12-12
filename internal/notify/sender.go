package notify

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/shoutrrr"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"

	"github.com/drzero42/nexorious/internal/apierror"
)

// Sender delivers a single rendered notification to one channel URL.
// Implementations must not panic on malformed URLs; return an error instead.
// A returned error must not carry the channel URL or any credential in it:
// the API shows it to the user and the worker logs it as is.
type Sender interface {
	Send(ctx context.Context, url, title, body string) error
}

// ShoutrrrSender is the production Sender backed by
// github.com/nicholas-fedor/shoutrrr. Every connection a send makes goes
// through the options of its DestinationPolicy (see senderOptions), which
// bound its time and its response size and refuse blocked addresses.
type ShoutrrrSender struct {
	policy  DestinationPolicy
	timeout time.Duration
}

// NewShoutrrrSender constructs a ShoutrrrSender that refuses the destinations
// policy blocks.
func NewShoutrrrSender(policy DestinationPolicy) *ShoutrrrSender {
	return &ShoutrrrSender{policy: policy, timeout: sendTimeout}
}

// Send delivers body (with title param) to the given Shoutrrr URL. The send
// ends when ctx does, and after sendTimeout at the latest.
//
// A URL of a service CheckService refuses fails before anything is dialled,
// with an error that matches [ErrServiceNotSupported].
//
// Its errors go through scrubSendError, which keeps the channel URL out. A
// send that fails after the policy refused one of its connections fails with
// an error that matches [ErrDestinationBlocked], whatever the service made of
// the dial error, and carries its API code.
func (s *ShoutrrrSender) Send(ctx context.Context, url, title, body string) error {
	if err := CheckService(url); err != nil {
		return err
	}
	var refused atomic.Bool
	opts := s.policy.senderOptions(s.timeout, &refused)
	if c, ok := opts.HTTPClient.(*http.Client); ok {
		defer c.CloseIdleConnections()
	}
	fail := func(prefix string, err error) error {
		scrubbed := scrubSendError(prefix, err, url)
		if refused.Load() {
			return apierror.New(apierror.NotificationDestinationBlocked).Wrap(refusedSendError{scrubbed})
		}
		return scrubbed
	}

	sender, err := shoutrrr.CreateSenderWithOptions(opts, url)
	if err != nil {
		return fail("notify: create sender", err)
	}
	defer sender.Close() //nolint:errcheck // nothing to do about a failed close after the send

	params := types.Params{}
	params.SetTitle(title)
	for _, e := range sender.SendContext(ctx, body, &params) {
		if e != nil {
			return fail("notify: send", e)
		}
	}
	return nil
}

// ErrServiceNotSupported is the sentinel of a send to a service this server
// does not send to. CheckService's error wraps it.
var ErrServiceNotSupported = errors.New("notify: unsupported service")

// unsupportedServices are the shoutrrr services no channel may use.
//
// MQTT: paho's ReadPacket allocates the remaining length a broker's packet
// header claims, up to 256 MiB, before it reads the packet, so a broker can
// make each connection attempt reserve that much. The read cap stops the read,
// not the allocation, and for mqtts the header arrives inside TLS the client
// sets up on top of the guarded connection, where the guard cannot see it.
var unsupportedServices = map[string]bool{"mqtt": true, "mqtts": true}

// CheckService returns an error matching [ErrServiceNotSupported] when
// channelURL names a service no channel may use, and nil otherwise. The error
// carries its API code, with the service's name and nothing else of the URL,
// so a handler answers with it as it is. The service
// is read from the URL's scheme as shoutrrr reads it: case-insensitive, and only
// the part before a "+". A URL that does not parse is left to shoutrrr to
// refuse.
func CheckService(channelURL string) error {
	u, err := url.Parse(channelURL)
	if err != nil {
		return nil
	}
	service, _, _ := strings.Cut(strings.ToLower(u.Scheme), "+")
	if unsupportedServices[service] {
		return apierror.New(apierror.NotificationServiceNotSupported, apierror.P("service", strings.ToUpper(service))).
			Wrap(ErrServiceNotSupported)
	}
	return nil
}

// refusedSendError is the scrubbed error of a send the policy refused. Its
// text is the scrubbed text; it matches ErrDestinationBlocked, whose text holds
// nothing of the channel URL.
type refusedSendError struct{ scrubbed error }

func (e refusedSendError) Error() string { return e.scrubbed.Error() }

func (e refusedSendError) Is(target error) bool { return target == ErrDestinationBlocked }

const (
	redactedURL    = "[redacted URL]"
	redactedSecret = "[redacted]"
	// minSecretLen is the shortest piece of a channel URL that is masked in an
	// error. Shorter pieces ("hook", "x") are too likely to match ordinary words.
	// The accepted cost: a credential under this length stays visible if a
	// service quotes it on its own, outside a URL.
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
// credential, longest first so a longer piece is masked before a piece of it.
//
// Everything after the scheme, whole and split on the separators services use
// inside it, covers the pieces as written. The decoded user, password, path,
// query values and fragment are added because an error may quote them decoded.
// Fixed service words are kept: the scheme, and a host of letters only, which
// several services fill with a literal (telegram://token@telegram,
// slack://hook:token@webhook).
func channelURLSecrets(channelURL string) []string {
	scheme, rest, _ := strings.Cut(channelURL, "://")
	keep := map[string]bool{strings.ToLower(scheme): true}
	secrets := map[string]bool{}
	add := func(v string) {
		pieces := strings.FieldsFunc(v, func(r rune) bool {
			return strings.ContainsRune("/:@?&=,;", r)
		})
		for _, piece := range append(pieces, v) {
			if len(piece) >= minSecretLen && !keep[strings.ToLower(piece)] {
				secrets[piece] = true
			}
		}
	}
	u, err := url.Parse(channelURL)
	if err == nil && isLettersOnly(u.Hostname()) {
		keep[strings.ToLower(u.Hostname())] = true
	}
	add(rest)
	if err == nil {
		if u.User != nil {
			add(u.User.Username())
			password, _ := u.User.Password()
			add(password)
		}
		add(u.Path)
		for _, vals := range u.Query() {
			for _, v := range vals {
				add(v)
			}
		}
		add(u.Fragment)
	}
	out := make([]string, 0, len(secrets))
	for v := range secrets {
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

// isLettersOnly reports whether s is non-empty and only ASCII letters.
func isLettersOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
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
