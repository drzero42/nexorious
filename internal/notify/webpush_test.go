package notify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// fixedVAPIDKeys returns a freshly generated key pair for a sender under test.
func fixedVAPIDKeys(t *testing.T) func(context.Context) (VAPIDKeys, error) {
	t.Helper()
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	return func(context.Context) (VAPIDKeys, error) { return VAPIDKeys{Public: pub, Private: priv}, nil }
}

// pushService is a fake push service answering every push with status.
type pushService struct {
	*httptest.Server
	hits atomic.Int32
	ttl  atomic.Value
	auth atomic.Value
}

func newPushService(t *testing.T, status int) *pushService {
	t.Helper()
	ps := &pushService{}
	ps.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ps.hits.Add(1)
		ps.ttl.Store(r.Header.Get("TTL"))
		ps.auth.Store(r.Header.Get("Authorization"))
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(status)
	}))
	t.Cleanup(ps.Close)
	return ps
}

func testWebPushSender(t *testing.T, policy DestinationPolicy) *WebPushSender {
	t.Helper()
	return &WebPushSender{policy: policy, timeout: sendTimeout, keys: fixedVAPIDKeys(t)}
}

func TestWebPushSenderSendsWithTTLAndVAPID(t *testing.T) {
	ps := newPushService(t, http.StatusCreated)
	s := testWebPushSender(t, BlockNone)

	err := s.Push(context.Background(), testPushSubscription(ps.URL+"/push/abc"), PushMessage{Title: "t", Body: "b", URL: "/dashboard"})
	if err != nil {
		t.Fatal(err)
	}
	if ps.hits.Load() != 1 {
		t.Fatalf("push service hits = %d, want 1", ps.hits.Load())
	}
	if got := ps.ttl.Load(); got != "86400" {
		t.Errorf("TTL = %q, want 86400", got)
	}
	if got, _ := ps.auth.Load().(string); !strings.HasPrefix(got, "vapid t=") {
		t.Errorf("Authorization = %q, want a VAPID header", got)
	}
}

func TestWebPushSenderGoneStatuses(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		ps := newPushService(t, status)
		err := testWebPushSender(t, BlockNone).Push(context.Background(), testPushSubscription(ps.URL+"/x"), PushMessage{})
		if !errors.Is(err, ErrPushGone) {
			t.Errorf("status %d: err = %v, want ErrPushGone", status, err)
		}
	}
}

func TestWebPushSenderOtherFailureIsNotGone(t *testing.T) {
	ps := newPushService(t, http.StatusInternalServerError)
	err := testWebPushSender(t, BlockNone).Push(context.Background(), testPushSubscription(ps.URL+"/secret-token"), PushMessage{})
	if err == nil || errors.Is(err, ErrPushGone) {
		t.Fatalf("err = %v, want a failure that is not ErrPushGone", err)
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Errorf("error %q carries the endpoint", err)
	}
}

func TestWebPushSenderRefusesBlockedDestination(t *testing.T) {
	ps := newPushService(t, http.StatusCreated)
	err := testWebPushSender(t, BlockLocal).Push(context.Background(), testPushSubscription(ps.URL+"/x"), PushMessage{})
	if !errors.Is(err, ErrDestinationBlocked) {
		t.Fatalf("err = %v, want ErrDestinationBlocked", err)
	}
	if ps.hits.Load() != 0 {
		t.Fatalf("push service was reached %d times", ps.hits.Load())
	}
}

func TestWebPushSenderUnreachableIsNotGone(t *testing.T) {
	ps := newPushService(t, http.StatusCreated)
	endpoint := ps.URL + "/x"
	ps.Close()
	err := testWebPushSender(t, BlockNone).Push(context.Background(), testPushSubscription(endpoint), PushMessage{})
	if err == nil || errors.Is(err, ErrPushGone) {
		t.Fatalf("err = %v, want a failure that is not ErrPushGone", err)
	}
}
