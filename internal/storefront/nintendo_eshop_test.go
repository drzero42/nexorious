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
	nintendoeshopsvc "github.com/drzero42/nexorious/internal/services/nintendoeshop"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeNintendoEShop stands in for Nintendo. It accepts any code, and records
// every call.
type fakeNintendoEShop struct {
	exchangeErr  error
	gotCode      string
	gotVerifier  string
	calls        int
	libraryToken string
}

func (f *fakeNintendoEShop) ExchangeCode(_ context.Context, code, verifier string) (string, error) {
	f.calls++
	f.gotCode, f.gotVerifier = code, verifier
	if f.exchangeErr != nil {
		return "", f.exchangeErr
	}
	return "session-tok", nil
}

func (f *fakeNintendoEShop) GetLibrary(_ context.Context, sessionToken string, _ int, _ func([]storefrontadapter.ExternalGameEntry) error) error {
	f.calls++
	f.libraryToken = sessionToken
	return nil
}

const goodNintendoLink = "npf5c38e31cd085304b://auth#session_state=s&session_token_code=the-code&state=x"

func TestStartNintendoEShopSignIn(t *testing.T) {
	client := &fakeNintendoEShop{}
	conns := NewConnections(testDB, testEncrypter(t), Clients{NintendoEShop: client})
	signIn, err := conns.StartNintendoEShopSignIn("u1")
	if err != nil {
		t.Fatal(err)
	}
	if client.calls != 0 {
		t.Errorf("starting called Nintendo %d times", client.calls)
	}
	u, err := url.Parse(signIn.LoginURL)
	if err != nil || u.Host != "accounts.nintendo.com" || u.Path != "/connect/1.0.0/authorize" {
		t.Fatalf("login URL = %q", signIn.LoginURL)
	}
	verifier, ok := conns.openNintendoEShopLogin("u1", signIn.AttemptID)
	if !ok {
		t.Fatal("the attempt id does not open")
	}
	sum := sha256.Sum256([]byte(verifier))
	if got, want := u.Query().Get("session_token_code_challenge"), base64.RawURLEncoding.EncodeToString(sum[:]); got != want {
		t.Errorf("challenge = %q, want the S256 of the sealed verifier %q", got, want)
	}
	if strings.Contains(signIn.AttemptID, verifier) || strings.Contains(signIn.LoginURL, verifier) {
		t.Error("the verifier travels in the clear")
	}
}

func TestConnectNintendoEShop(t *testing.T) {
	ctx := context.Background()
	start := func(t *testing.T, conns *Connections, userID string) string {
		t.Helper()
		signIn, err := conns.StartNintendoEShopSignIn(userID)
		if err != nil {
			t.Fatal(err)
		}
		return signIn.AttemptID
	}

	for _, tc := range []struct {
		name    string
		client  fakeNintendoEShop
		attempt func(t *testing.T, conns *Connections, userID string) string
		link    string
		later   time.Duration
		want    error
	}{
		{name: "no attempt id", attempt: func(*testing.T, *Connections, string) string { return "" }, link: goodNintendoLink, want: ErrNintendoEShopAttemptIDMissing},
		{name: "no link", attempt: start, link: "  ", want: ErrNintendoEShopLinkMissing},
		{name: "not the button's link", attempt: start, link: "https://accounts.nintendo.com/", want: ErrNintendoEShopNotASignInLink},
		{name: "attempt id is not ours", attempt: func(*testing.T, *Connections, string) string { return "enc:v1:garbage" }, link: goodNintendoLink, want: ErrNintendoEShopAttemptUnusable},
		{name: "another user's attempt", attempt: func(t *testing.T, conns *Connections, _ string) string { return start(t, conns, "someone-else") }, link: goodNintendoLink, want: ErrNintendoEShopAttemptUnusable},
		{name: "an itch.io attempt", attempt: func(t *testing.T, conns *Connections, userID string) string {
			ct, err := conns.encrypter.Encrypt(fmt.Appendf(nil, `{"kind":"itch-io-login","code_verifier":"v","user_id":%q,"expires_at":%q}`, userID, time.Now().Add(time.Hour).Format(time.RFC3339)))
			if err != nil {
				t.Fatal(err)
			}
			return ct
		}, link: goodNintendoLink, want: ErrNintendoEShopAttemptUnusable},
		{name: "attempt older than fifteen minutes", attempt: start, link: goodNintendoLink, later: 16 * time.Minute, want: ErrNintendoEShopAttemptUnusable},
		{name: "Nintendo rejects the code", client: fakeNintendoEShop{exchangeErr: fmt.Errorf("%w: HTTP 400", nintendoeshopsvc.ErrCodeRejected)}, attempt: start, link: goodNintendoLink, want: ErrNintendoEShopCodeRejected},
		{name: "Nintendo unreachable", client: fakeNintendoEShop{exchangeErr: errors.New("dial tcp: timeout")}, attempt: start, link: goodNintendoLink, want: ErrNintendoEShopSignInFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			client := tc.client
			conns := NewConnections(testDB, testEncrypter(t), Clients{NintendoEShop: &client})
			attempt := tc.attempt(t, conns, userID)
			conns.SetNintendoEShopLoginClockForTest(func() time.Time { return time.Now().Add(tc.later) })
			if err := conns.ConnectNintendoEShop(ctx, userID, attempt, tc.link); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if connected(t, conns, userID, "nintendo-eshop") {
				t.Error("a rejected sign-in was stored")
			}
		})
	}

	t.Run("stores the session token and syncs with it", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		client := &fakeNintendoEShop{}
		conns := NewConnections(testDB, testEncrypter(t), Clients{NintendoEShop: client})
		attempt := start(t, conns, userID)
		wantVerifier, _ := conns.openNintendoEShopLogin(userID, attempt)
		conns.SetNintendoEShopLoginClockForTest(func() time.Time { return time.Now().Add(14 * time.Minute) })

		if err := conns.ConnectNintendoEShop(ctx, userID, attempt, " "+goodNintendoLink+"\n"); err != nil {
			t.Fatal(err)
		}
		if client.gotCode != "the-code" || client.gotVerifier != wantVerifier {
			t.Errorf("exchanged %q with %q", client.gotCode, client.gotVerifier)
		}
		st, err := conns.Status(ctx, userID, "nintendo-eshop")
		if err != nil || !st.Connected {
			t.Errorf("status = %+v, %v; want connected", st, err)
		}

		var cfg models.UserSyncConfig
		if err := testDB.NewSelect().Model(&cfg).Where("user_id = ? AND storefront = ?", userID, "nintendo-eshop").Scan(ctx); err != nil {
			t.Fatal(err)
		}
		adapter, err := conns.AdapterFactory()(ctx, "nintendo-eshop", cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := adapter.GetLibrary(ctx, 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if client.libraryToken != "session-tok" {
			t.Errorf("synced with %q, want the stored session token", client.libraryToken)
		}
	})
}
