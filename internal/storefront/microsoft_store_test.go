package storefront

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	microsoftstoresvc "github.com/drzero42/nexorious/internal/services/microsoftstore"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeMicrosoftStore stands in for Microsoft. It hands out the device code
// "dev-1" and records every call.
type fakeMicrosoftStore struct {
	startErr   error
	pollErr    error
	accountErr error
	refreshed  microsoftstoresvc.Tokens
	refreshErr error

	polled       []string
	accountToken string
	refreshedBy  string
	libraryToken string
}

func (f *fakeMicrosoftStore) StartDeviceCode(context.Context) (microsoftstoresvc.DeviceCode, error) {
	if f.startErr != nil {
		return microsoftstoresvc.DeviceCode{}, f.startErr
	}
	return microsoftstoresvc.DeviceCode{DeviceCode: "dev-1", UserCode: "ABCD1234", VerificationURI: "https://www.microsoft.com/link", ExpiresIn: 900, Interval: 5}, nil
}

func (f *fakeMicrosoftStore) PollDeviceCode(_ context.Context, deviceCode string) (microsoftstoresvc.Tokens, error) {
	f.polled = append(f.polled, deviceCode)
	if f.pollErr != nil {
		return microsoftstoresvc.Tokens{}, f.pollErr
	}
	return microsoftstoresvc.Tokens{AccessToken: "access-1", RefreshToken: "refresh-1"}, nil
}

func (f *fakeMicrosoftStore) Account(_ context.Context, accessToken string) (microsoftstoresvc.Account, error) {
	f.accountToken = accessToken
	if f.accountErr != nil {
		return microsoftstoresvc.Account{}, f.accountErr
	}
	return microsoftstoresvc.Account{XUID: "2533274800000000", Gamertag: "Player One"}, nil
}

func (f *fakeMicrosoftStore) Refresh(_ context.Context, refreshToken string) (microsoftstoresvc.Tokens, error) {
	f.refreshedBy = refreshToken
	return f.refreshed, f.refreshErr
}

func (f *fakeMicrosoftStore) GetLibrary(_ context.Context, accessToken string, _ func([]storefrontadapter.ExternalGameEntry) error) ([]storefrontadapter.OwnedExtra, error) {
	f.libraryToken = accessToken
	return nil, nil
}

func TestStartMicrosoftStoreSignIn(t *testing.T) {
	conns := NewConnections(testDB, testEncrypter(t), Clients{MicrosoftStore: &fakeMicrosoftStore{}})
	signIn, err := conns.StartMicrosoftStoreSignIn(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if signIn.UserCode != "ABCD1234" || signIn.VerificationURI != "https://www.microsoft.com/link" {
		t.Errorf("sign-in = %+v", signIn)
	}
	if signIn.ExpiresIn != 15*time.Minute || signIn.Interval != 5*time.Second {
		t.Errorf("expires in %s, interval %s", signIn.ExpiresIn, signIn.Interval)
	}
	if strings.Contains(signIn.AttemptID, "dev-1") {
		t.Error("the device code travels in the clear")
	}
	if code, ok := conns.openMicrosoftStoreLogin("u1", signIn.AttemptID); !ok || code != "dev-1" {
		t.Errorf("the attempt id opens to %q, %v", code, ok)
	}

	failing := NewConnections(testDB, testEncrypter(t), Clients{MicrosoftStore: &fakeMicrosoftStore{startErr: errors.New("down")}})
	if _, err := failing.StartMicrosoftStoreSignIn(context.Background(), "u1"); !errors.Is(err, ErrMicrosoftStoreSignInFailed) {
		t.Errorf("err = %v, want ErrMicrosoftStoreSignInFailed", err)
	}
}

func TestConnectMicrosoftStore(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		client  fakeMicrosoftStore
		wantErr error
	}{
		{name: "the code has not been entered", client: fakeMicrosoftStore{pollErr: microsoftstoresvc.ErrAuthorizationPending}, wantErr: ErrMicrosoftStorePending},
		{name: "the code expired at Microsoft", client: fakeMicrosoftStore{pollErr: microsoftstoresvc.ErrCodeExpired}, wantErr: ErrMicrosoftStoreAttemptUnusable},
		{name: "the user declined", client: fakeMicrosoftStore{pollErr: microsoftstoresvc.ErrCodeDeclined}, wantErr: ErrMicrosoftStoreDeclined},
		{name: "Microsoft is down", client: fakeMicrosoftStore{pollErr: errors.New("down")}, wantErr: ErrMicrosoftStoreSignInFailed},
		{name: "the account has no Xbox profile", client: fakeMicrosoftStore{accountErr: microsoftstoresvc.ErrNoXboxProfile}, wantErr: ErrMicrosoftStoreNoXboxProfile},
		{name: "the profile cannot be read", client: fakeMicrosoftStore{accountErr: errors.New("down")}, wantErr: ErrMicrosoftStoreSignInFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			client := tc.client
			conns := NewConnections(testDB, testEncrypter(t), Clients{MicrosoftStore: &client})
			signIn, err := conns.StartMicrosoftStoreSignIn(ctx, userID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := conns.ConnectMicrosoftStore(ctx, userID, signIn.AttemptID); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			if connected(t, conns, userID, "microsoft-store") {
				t.Error("a Connection was stored")
			}
		})
	}

	t.Run("the code has been entered", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		client := &fakeMicrosoftStore{}
		conns := NewConnections(testDB, testEncrypter(t), Clients{MicrosoftStore: client})
		signIn, err := conns.StartMicrosoftStoreSignIn(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		gamertag, err := conns.ConnectMicrosoftStore(ctx, userID, signIn.AttemptID)
		if err != nil {
			t.Fatal(err)
		}
		if gamertag != "Player One" || client.accountToken != "access-1" {
			t.Errorf("gamertag = %q, profile read with %q", gamertag, client.accountToken)
		}
		creds := loadedAs[MicrosoftStoreCredentials](t, conns, userID, "microsoft-store")
		if creds.RefreshToken != "refresh-1" || creds.Gamertag != "Player One" {
			t.Errorf("stored = %+v", creds)
		}
	})

	// An attempt finishes only for the user who started it, on this server,
	// before it expires: none of these reaches Microsoft.
	t.Run("an attempt that is not this user's to finish", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		client := &fakeMicrosoftStore{}
		conns := NewConnections(testDB, testEncrypter(t), Clients{MicrosoftStore: client})
		now := time.Now()
		conns.SetMicrosoftStoreLoginClockForTest(func() time.Time { return now })
		signIn, err := conns.StartMicrosoftStoreSignIn(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		other, err := conns.StartMicrosoftStoreSignIn(ctx, "someone-else")
		if err != nil {
			t.Fatal(err)
		}
		foreign, err := conns.encrypter.Encrypt([]byte(`{"kind":"itch-io-login","device_code":"dev-1","user_id":"` + userID + `","expires_at":"2999-01-01T00:00:00Z"}`))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := conns.ConnectMicrosoftStore(ctx, userID, ""); !errors.Is(err, ErrMicrosoftStoreAttemptIDMissing) {
			t.Errorf("no attempt id: err = %v", err)
		}
		for name, attemptID := range map[string]string{
			"another user's":       other.AttemptID,
			"another kind":         foreign,
			"not from this server": "not-a-ciphertext",
			"too long":             strings.Repeat("a", maxMicrosoftStoreAttemptIDLen+1),
		} {
			if _, err := conns.ConnectMicrosoftStore(ctx, userID, attemptID); !errors.Is(err, ErrMicrosoftStoreAttemptUnusable) {
				t.Errorf("%s: err = %v, want ErrMicrosoftStoreAttemptUnusable", name, err)
			}
		}
		now = now.Add(15*time.Minute + time.Second)
		if _, err := conns.ConnectMicrosoftStore(ctx, userID, signIn.AttemptID); !errors.Is(err, ErrMicrosoftStoreAttemptUnusable) {
			t.Errorf("expired: err = %v, want ErrMicrosoftStoreAttemptUnusable", err)
		}
		if len(client.polled) != 0 {
			t.Errorf("Microsoft was asked about %v", client.polled)
		}
		if connected(t, conns, userID, "microsoft-store") {
			t.Error("a Connection was stored")
		}
	})
}

// A sync stores the refresh token Microsoft hands back and keeps the gamertag.
func TestMicrosoftStoreSyncStoresTheNewRefreshToken(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	client := &fakeMicrosoftStore{refreshed: microsoftstoresvc.Tokens{AccessToken: "access-2", RefreshToken: "refresh-2"}}
	conns := NewConnections(testDB, testEncrypter(t), Clients{MicrosoftStore: client})
	if err := conns.Store(ctx, userID, "microsoft-store", MicrosoftStoreCredentials{RefreshToken: "refresh-1", Gamertag: "Player One"}); err != nil {
		t.Fatal(err)
	}

	adapter, err := conns.AdapterFactory()(ctx, "microsoft-store", syncConfig(t, userID, "microsoft-store"))
	if err != nil {
		t.Fatal(err)
	}
	if err := adapter.GetLibrary(ctx, 0, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if client.refreshedBy != "refresh-1" || client.libraryToken != "access-2" {
		t.Errorf("refreshed with %q, library read with %q", client.refreshedBy, client.libraryToken)
	}
	creds := loadedAs[MicrosoftStoreCredentials](t, conns, userID, "microsoft-store")
	if creds.RefreshToken != "refresh-2" || creds.Gamertag != "Player One" {
		t.Errorf("stored = %+v", creds)
	}
}

func TestMicrosoftStoreURL(t *testing.T) {
	if got, ok := StoreURL("microsoft-store", "9PP5G1F0C2B6"); !ok || got != "https://www.microsoft.com/store/productId/9PP5G1F0C2B6" {
		t.Errorf("url = %q, %v", got, ok)
	}
	for _, link := range []string{"../evil", "9PP5G1F0C2B6/x", "short", "9PP5G1F0C2B6?x=1"} {
		if got, ok := StoreURL("microsoft-store", link); ok {
			t.Errorf("link %q gave %q", link, got)
		}
	}
}
