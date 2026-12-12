package notify

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRecorderSenderRecords(t *testing.T) {
	r := NewRecorderSender()
	if err := r.Send(context.Background(), "noop://", "Title", "Body"); err != nil {
		t.Fatalf("recorder Send returned error: %v", err)
	}
	sent := r.Sent()
	if len(sent) != 1 {
		t.Fatalf("expected 1 recorded send, got %d", len(sent))
	}
	if sent[0].URL != "noop://" || sent[0].Title != "Title" || sent[0].Body != "Body" {
		t.Errorf("unexpected recorded send: %+v", sent[0])
	}
}

func TestRecorderSenderReturnsErr(t *testing.T) {
	r := NewRecorderSender()
	r.Err = errors.New("forced")
	if err := r.Send(context.Background(), "noop://", "T", "B"); err == nil {
		t.Fatal("expected forced error, got nil")
	}
	if len(r.Sent()) != 1 {
		t.Fatalf("message should still be recorded on error, got %d", len(r.Sent()))
	}
}

func TestShoutrrrSenderInvalidURL(t *testing.T) {
	s := NewShoutrrrSender(BlockNone)
	if err := s.Send(context.Background(), "this-is-not-a-valid-shoutrrr-url", "T", "B"); err == nil {
		t.Error("expected error for invalid shoutrrr URL, got nil")
	}
}

// closedLocalPort returns a local port nothing listens on.
func closedLocalPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	_, port, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	return port
}

// A failed HTTP delivery puts the request URL, token included, in Go's error.
// The error Send returns must keep the reason and drop the URL.
func TestShoutrrrSenderErrorHidesURL(t *testing.T) {
	const token = "s3cr3tWebhookToken"
	channelURL := "generic://127.0.0.1:" + closedLocalPort(t) + "/hooks/" + token + "?disabletls=yes"

	err := NewShoutrrrSender(BlockNone).Send(context.Background(), channelURL, "T", "B")
	if err == nil {
		t.Fatal("expected a send error to a closed port, got nil")
	}
	msg := err.Error()
	if strings.Contains(msg, token) || strings.Contains(msg, "/hooks/") {
		t.Errorf("error leaks the channel URL: %q", msg)
	}
	if !strings.Contains(msg, "connection refused") {
		t.Errorf("error lost the failure reason: %q", msg)
	}
}

// An invalid Telegram token (its bot id is not numeric, so no request is made)
// is quoted in shoutrrr's config error with no URL around it.
func TestShoutrrrSenderErrorHidesBareToken(t *testing.T) {
	err := NewShoutrrrSender(BlockNone).Send(context.Background(), "telegram://botABCDEFGH:notAValidTokenAtAll@telegram?chats=1", "T", "B")
	if err == nil {
		t.Fatal("expected an invalid-token error, got nil")
	}
	msg := err.Error()
	if strings.Contains(msg, "botABCDEFGH") || strings.Contains(msg, "notAValidTokenAtAll") {
		t.Errorf("error leaks the token: %q", msg)
	}
	if !strings.Contains(msg, "invalid telegram token") {
		t.Errorf("error lost the failure reason: %q", msg)
	}
}

func TestScrubSendError(t *testing.T) {
	tests := []struct {
		name       string
		channelURL string
		err        string
		leaks      []string
		keeps      []string
	}{
		{
			// The URL in the error is Discord's endpoint, not the channel URL.
			name:       "derived service URL",
			channelURL: "discord://tokenAbc123XYZ@987654321098",
			err:        `failed to send discord notification: Post "https://discord.com/api/webhooks/987654321098/tokenAbc123XYZ": dial tcp: i/o timeout`,
			leaks:      []string{"tokenAbc123XYZ", "987654321098", "discord.com"},
			keeps:      []string{"failed to send discord notification", "i/o timeout"},
		},
		{
			// Slack's token sits in the password; its host is the literal
			// "webhook", which names the service and is kept.
			name:       "token outside a URL, service word kept",
			channelURL: "slack://hook:T0000AAAA-B0000BBBB-XXXXXXXXXXXX@webhook",
			err:        "webhook status: 404 Not Found for hook:T0000AAAA-B0000BBBB-XXXXXXXXXXXX",
			leaks:      []string{"T0000AAAA-B0000BBBB-XXXXXXXXXXXX"},
			keeps:      []string{"webhook status: 404 Not Found"},
		},
		{
			name:       "plain reason untouched",
			channelURL: "ntfy://ntfy.sh/mytopic123",
			err:        "got HTTP 500 Internal Server Error",
			keeps:      []string{"got HTTP 500 Internal Server Error"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := scrubSendError("notify: send", errors.New(tt.err), tt.channelURL).Error()
			for _, s := range tt.leaks {
				if strings.Contains(msg, s) {
					t.Errorf("scrubbed error still contains %q: %q", s, msg)
				}
			}
			for _, s := range tt.keeps {
				if !strings.Contains(msg, s) {
					t.Errorf("scrubbed error lost %q: %q", s, msg)
				}
			}
		})
	}
}

// An MQTT broker can make the client reserve up to 256 MiB per connection
// before the read cap applies, so MQTT channels are refused before any dial.
func TestShoutrrrSenderRefusesMQTT(t *testing.T) {
	var hits atomic.Int32
	addr := tcpServer(t, func(net.Conn) { hits.Add(1) })
	for _, raw := range []string{
		"mqtt://user:s3cretpass@" + addr + "/topic",
		"MQTTS://user:s3cretpass@" + addr + "/topic",
		"mqtt+custom://user:s3cretpass@" + addr + "/topic",
	} {
		err := NewShoutrrrSender(BlockNone).Send(context.Background(), raw, "T", "B")
		if !errors.Is(err, ErrServiceNotSupported) {
			t.Errorf("%s: err = %v, want ErrServiceNotSupported", raw, err)
			continue
		}
		if !strings.Contains(err.Error(), "not supported") {
			t.Errorf("%s: error %q does not say the service is not supported", raw, err)
		}
		for _, piece := range []string{"s3cretpass", addr, "topic"} {
			if strings.Contains(err.Error(), piece) {
				t.Errorf("%s: error %q carries %q of the URL", raw, err, piece)
			}
		}
	}
	if hits.Load() != 0 {
		t.Errorf("a refused MQTT send dialled the broker %d times", hits.Load())
	}
}

func TestCheckService(t *testing.T) {
	for raw, want := range map[string]bool{
		"mqtt://host/t":        false,
		"MqTtS://host/t":       false,
		"mqtt+x://host/t":      false,
		"xmpp://u:p@host":      true,
		"generic://host/hook":  true,
		"discord://token@id":   true,
		"not a url at all ://": true,
	} {
		err := CheckService(raw)
		if got := err == nil; got != want {
			t.Errorf("CheckService(%q) = %v, want supported=%v", raw, err, want)
		}
	}
}
