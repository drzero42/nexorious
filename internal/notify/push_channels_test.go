package notify

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/apierror"
)

// testPushSubscription returns a well-formed subscription for endpoint, with
// a browser key that is a real P-256 point, so a push to it can be encrypted.
func testPushSubscription(endpoint string) PushSubscription {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return PushSubscription{
		Endpoint: endpoint,
		P256dh:   base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
	}
}

func countPushChannels(t *testing.T) int {
	t.Helper()
	n, err := testDB.NewSelect().Table("push_channels").Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

func TestSubscribePushCreatesOneChannelPerEndpoint(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	uid := insertWorkerUser(t, "alice", false)
	sub := testPushSubscription("https://push.example.com/a")

	first, err := SubscribePush(ctx, testDB, uid, "Firefox on Linux", sub)
	if err != nil {
		t.Fatal(err)
	}
	if first.Name != "Firefox on Linux" || first.UserID != uid {
		t.Fatalf("got %+v", first)
	}
	if _, err := RenamePushChannel(ctx, testDB, uid, first.ID, "Work laptop"); err != nil {
		t.Fatal(err)
	}

	// The same browser subscribing again keeps its one channel and its name.
	again, err := SubscribePush(ctx, testDB, uid, "Firefox on Linux", sub)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID || again.Name != "Work laptop" {
		t.Fatalf("resubscribe got %+v, want id %s named Work laptop", again, first.ID)
	}
	if n := countPushChannels(t); n != 1 {
		t.Fatalf("push channels = %d, want 1", n)
	}
}

func TestSubscribePushMovesEndpointToNewUser(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	alice := insertWorkerUser(t, "alice", false)
	bob := insertWorkerUser(t, "bob", false)
	sub := testPushSubscription("https://push.example.com/shared")

	if _, err := SubscribePush(ctx, testDB, alice, "Chrome on Windows", sub); err != nil {
		t.Fatal(err)
	}
	if _, err := SubscribePush(ctx, testDB, bob, "Chrome on Windows", sub); err != nil {
		t.Fatal(err)
	}
	if n := countPushChannels(t); n != 1 {
		t.Fatalf("push channels = %d, want 1", n)
	}
	aliceChannels, err := ListPushChannels(ctx, testDB, alice)
	if err != nil {
		t.Fatal(err)
	}
	bobChannels, err := ListPushChannels(ctx, testDB, bob)
	if err != nil {
		t.Fatal(err)
	}
	if len(aliceChannels) != 0 || len(bobChannels) != 1 {
		t.Fatalf("alice has %d, bob has %d; want 0 and 1", len(aliceChannels), len(bobChannels))
	}
}

func TestSubscribePushRejectsMalformedSubscriptions(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	uid := insertWorkerUser(t, "alice", false)
	good := testPushSubscription("https://push.example.com/a")
	cases := map[string]PushSubscription{
		"http endpoint":     {Endpoint: "http://push.example.com/a", P256dh: good.P256dh, Auth: good.Auth},
		"relative endpoint": {Endpoint: "/a", P256dh: good.P256dh, Auth: good.Auth},
		"long endpoint":     {Endpoint: "https://push.example.com/" + strings.Repeat("a", 4096), P256dh: good.P256dh, Auth: good.Auth},
		"short p256dh":      {Endpoint: good.Endpoint, P256dh: good.Auth, Auth: good.Auth},
		"bad auth":          {Endpoint: good.Endpoint, P256dh: good.P256dh, Auth: "!!"},
	}
	for name, sub := range cases {
		_, err := SubscribePush(ctx, testDB, uid, "x", sub)
		apiErr, ok := errors.AsType[*apierror.Error](err)
		if !ok || apiErr.Code() != apierror.PushSubscriptionInvalid {
			t.Errorf("%s: err = %v, want push_subscription_invalid", name, err)
		}
	}
	if n := countPushChannels(t); n != 0 {
		t.Fatalf("push channels = %d, want 0", n)
	}
}

func TestDeletePushChannelOnlyTouchesOwnChannels(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	alice := insertWorkerUser(t, "alice", false)
	bob := insertWorkerUser(t, "bob", false)
	ch, err := SubscribePush(ctx, testDB, alice, "x", testPushSubscription("https://push.example.com/a"))
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := DeletePushChannel(ctx, testDB, bob, ch.ID); err != nil || ok {
		t.Fatalf("bob deleting alice's channel: ok=%v err=%v", ok, err)
	}
	if err := DeletePushChannelByEndpoint(ctx, testDB, bob, "https://push.example.com/a"); err != nil {
		t.Fatal(err)
	}
	if n := countPushChannels(t); n != 1 {
		t.Fatalf("push channels = %d, want 1", n)
	}
	if err := DeletePushChannelByEndpoint(ctx, testDB, alice, "https://push.example.com/a"); err != nil {
		t.Fatal(err)
	}
	if n := countPushChannels(t); n != 0 {
		t.Fatalf("push channels = %d, want 0", n)
	}
}
