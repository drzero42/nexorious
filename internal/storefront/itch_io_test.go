package storefront

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/db/models"
	itchiosvc "github.com/drzero42/nexorious/internal/services/itchio"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeItchIO stands in for itch.io. It accepts the code "good" with any
// verifier, and records every call.
type fakeItchIO struct {
	exchangeErr  error
	usernameErr  error
	gotCode      string
	gotVerifier  string
	gotToken     string
	calls        int
	libraryToken string
}

func (f *fakeItchIO) ExchangeCode(_ context.Context, code, verifier string) (string, error) {
	f.calls++
	f.gotCode, f.gotVerifier = code, verifier
	if f.exchangeErr != nil {
		return "", f.exchangeErr
	}
	return "tok", nil
}

func (f *fakeItchIO) Username(_ context.Context, token string) (string, error) {
	f.calls++
	f.gotToken = token
	if f.usernameErr != nil {
		return "", f.usernameErr
	}
	return "player1", nil
}

func (f *fakeItchIO) GetLibrary(_ context.Context, token string, _ func([]storefrontadapter.ExternalGameEntry) error) error {
	f.calls++
	f.libraryToken = token
	return nil
}

func TestStartItchIOSignIn(t *testing.T) {
	client := &fakeItchIO{}
	conns := NewConnections(testDB, testEncrypter(t), Clients{ItchIO: client})
	signIn, err := conns.StartItchIOSignIn("u1")
	if err != nil {
		t.Fatal(err)
	}
	if client.calls != 0 {
		t.Errorf("starting called itch.io %d times", client.calls)
	}
	u, err := url.Parse(signIn.LoginURL)
	if err != nil || u.Host != "itch.io" || u.Path != "/user/oauth" {
		t.Fatalf("login URL = %q", signIn.LoginURL)
	}
	verifier, ok := conns.openItchIOLogin("u1", signIn.AttemptID)
	if !ok {
		t.Fatal("the attempt id does not open")
	}
	sum := sha256.Sum256([]byte(verifier))
	if got, want := u.Query().Get("code_challenge"), base64.RawURLEncoding.EncodeToString(sum[:]); got != want {
		t.Errorf("code_challenge = %q, want the S256 of the sealed verifier %q", got, want)
	}
	if strings.Contains(signIn.AttemptID, verifier) || strings.Contains(signIn.LoginURL, verifier) {
		t.Error("the verifier travels in the clear")
	}
}

func TestConnectItchIO(t *testing.T) {
	ctx := context.Background()
	start := func(t *testing.T, conns *Connections, userID string) string {
		t.Helper()
		signIn, err := conns.StartItchIOSignIn(userID)
		if err != nil {
			t.Fatal(err)
		}
		return signIn.AttemptID
	}

	for _, tc := range []struct {
		name    string
		client  fakeItchIO
		attempt func(t *testing.T, conns *Connections, userID string) string
		code    string
		later   time.Duration
		want    error
	}{
		{name: "no attempt id", attempt: func(*testing.T, *Connections, string) string { return "" }, code: "good", want: ErrItchIOAttemptIDMissing},
		{name: "no code", attempt: start, code: "  ", want: ErrItchIOCodeMissing},
		{name: "attempt id is not ours", attempt: func(*testing.T, *Connections, string) string { return "enc:v1:garbage" }, code: "good", want: ErrItchIOAttemptUnusable},
		{name: "another user's attempt", attempt: func(t *testing.T, conns *Connections, _ string) string { return start(t, conns, "someone-else") }, code: "good", want: ErrItchIOAttemptUnusable},
		{name: "an Amazon attempt", attempt: func(t *testing.T, conns *Connections, userID string) string {
			ct, err := conns.encrypter.Encrypt(fmt.Appendf(nil, `{"kind":"amazon-games-login","code_verifier":"v","user_id":%q,"expires_at":%q}`, userID, time.Now().Add(time.Hour).Format(time.RFC3339)))
			if err != nil {
				t.Fatal(err)
			}
			return ct
		}, code: "good", want: ErrItchIOAttemptUnusable},
		{name: "attempt older than fifteen minutes", attempt: start, code: "good", later: 16 * time.Minute, want: ErrItchIOAttemptUnusable},
		{name: "itch.io rejects the code", client: fakeItchIO{exchangeErr: fmt.Errorf("%w: 400", itchiosvc.ErrCodeRejected)}, attempt: start, code: "used", want: ErrItchIOCodeRejected},
		{name: "itch.io unreachable", client: fakeItchIO{exchangeErr: errors.New("dial tcp: timeout")}, attempt: start, code: "good", want: ErrItchIOSignInFailed},
		{name: "profile refused", client: fakeItchIO{usernameErr: storefrontadapter.ErrCredentials}, attempt: start, code: "good", want: ErrItchIOSignInFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			client := tc.client
			conns := NewConnections(testDB, testEncrypter(t), Clients{ItchIO: &client})
			attempt := tc.attempt(t, conns, userID)
			conns.SetItchIOLoginClockForTest(func() time.Time { return time.Now().Add(tc.later) })
			if _, err := conns.ConnectItchIO(ctx, userID, attempt, tc.code); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if connected(t, conns, userID, "itch-io") {
				t.Error("a rejected sign-in was stored")
			}
		})
	}

	t.Run("stores the token and username, shown as the account, and syncs with the token", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		client := &fakeItchIO{}
		conns := NewConnections(testDB, testEncrypter(t), Clients{ItchIO: client})
		attempt := start(t, conns, userID)
		wantVerifier, _ := conns.openItchIOLogin(userID, attempt)
		conns.SetItchIOLoginClockForTest(func() time.Time { return time.Now().Add(14 * time.Minute) })

		name, err := conns.ConnectItchIO(ctx, userID, attempt, " good\n")
		if err != nil {
			t.Fatal(err)
		}
		if name != "player1" {
			t.Errorf("name = %q, want player1", name)
		}
		if client.gotCode != "good" || client.gotVerifier != wantVerifier || client.gotToken != "tok" {
			t.Errorf("exchanged %q with %q, profile with %q", client.gotCode, client.gotVerifier, client.gotToken)
		}
		st, err := conns.Status(ctx, userID, "itch-io")
		if err != nil || !st.Connected || st.Account != "player1" {
			t.Errorf("status = %+v, %v; want connected as player1", st, err)
		}

		var cfg models.UserSyncConfig
		if err := testDB.NewSelect().Model(&cfg).Where("user_id = ? AND storefront = ?", userID, "itch-io").Scan(ctx); err != nil {
			t.Fatal(err)
		}
		adapter, err := conns.AdapterFactory()(ctx, "itch-io", cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := adapter.GetLibrary(ctx, 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if client.libraryToken != "tok" {
			t.Errorf("synced with %q, want the stored token", client.libraryToken)
		}
	})
}

// Disconnecting deletes the stored token and never calls itch.io: revoking
// it would break every other Nexorious connected to the same account.
func TestDisconnectItchIO(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	client := &fakeItchIO{}
	conns := NewConnections(testDB, testEncrypter(t), Clients{ItchIO: client})
	if err := conns.Store(ctx, userID, "itch-io", ItchIOCredentials{Token: "tok", Username: "player1"}); err != nil {
		t.Fatal(err)
	}
	if err := conns.Disconnect(ctx, userID, "itch-io"); err != nil {
		t.Fatal(err)
	}
	if connected(t, conns, userID, "itch-io") {
		t.Error("the token is still stored")
	}
	if client.calls != 0 {
		t.Errorf("disconnecting called itch.io %d times", client.calls)
	}
}
