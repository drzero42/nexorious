package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
)

// Each storefront's status names the account from its stored sign-in.
func TestStatusAccount(t *testing.T) {
	for _, tc := range []struct {
		name       string
		storefront string
		stored     any
		want       string
	}{
		{"steam", "steam", SteamCredentials{WebAPIKey: "k", SteamID: "s", DisplayName: "Ana"}, "Ana"},
		{"playstation store", "playstation-store", PlayStationStoreCredentials{NPSSOToken: "t", OnlineID: "ana_psn"}, "ana_psn"},
		{"gog", "gog", GOGCredentials{RefreshToken: "r", Username: "ana"}, "ana"},
		{"humble bundle stores no name", "humble-bundle", HumbleBundleCredentials{SessionCookie: "c"}, ""},
		{"epic", "epic-games-store", map[string]string{"user.json": `{"displayName":"Ana"}`}, "Ana"},
		{"epic snapshot without user.json", "epic-games-store", map[string]string{"other.json": "{}"}, ""},
		{"amazon", "amazon-games", json.RawMessage(`{"extensions":{"customer_info":{"given_name":"Ana"}}}`), "Ana"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			conns := NewConnections(testDB, testEncrypter(t), reachableClients(t))
			if err := conns.Store(context.Background(), userID, tc.storefront, tc.stored); err != nil {
				t.Fatal(err)
			}
			st, err := conns.Status(context.Background(), userID, tc.storefront)
			if err != nil {
				t.Fatalf("status: %v", err)
			}
			if want := (Status{Connected: true, Account: tc.want}); st != want {
				t.Errorf("status = %+v, want %+v", st, want)
			}
		})
	}
}

func TestStatusStates(t *testing.T) {
	ctx := context.Background()

	t.Run("nothing stored", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		st, err := NewConnections(testDB, testEncrypter(t), Clients{}).Status(ctx, userID, "steam")
		if err != nil || st != (Status{}) {
			t.Errorf("status = %+v, %v; want not connected", st, err)
		}
	})

	t.Run("a sign-in that does not decrypt is undecryptable", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		seedStoredSignIn(t, userID, "steam", "enc:v1:not-ciphertext")
		st, err := NewConnections(testDB, testEncrypter(t), Clients{}).Status(ctx, userID, "steam")
		if err != nil {
			t.Fatal(err)
		}
		if want := (Status{Connected: true, Undecryptable: true, CredentialsError: true}); st != want {
			t.Errorf("status = %+v, want %+v", st, want)
		}
	})

	t.Run("a flagged sign-in reports the credentials error", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		conns := NewConnections(testDB, testEncrypter(t), Clients{})
		if err := conns.Store(ctx, userID, "gog", GOGCredentials{Username: "ana"}); err != nil {
			t.Fatal(err)
		}
		if _, err := testDB.ExecContext(ctx, `UPDATE user_sync_configs SET credentials_error = true WHERE user_id = ?`, userID); err != nil {
			t.Fatal(err)
		}
		st, err := conns.Status(ctx, userID, "gog")
		if err != nil {
			t.Fatal(err)
		}
		if want := (Status{Connected: true, CredentialsError: true, Account: "ana"}); st != want {
			t.Errorf("status = %+v, want %+v", st, want)
		}
	})

	t.Run("a sign-in that does not decode is ErrUndecodable", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		enc := testEncrypter(t)
		ct, err := enc.Encrypt([]byte(`"not an object"`))
		if err != nil {
			t.Fatal(err)
		}
		seedStoredSignIn(t, userID, "steam", ct)
		if _, err := NewConnections(testDB, enc, Clients{}).Status(ctx, userID, "steam"); !errors.Is(err, ErrUndecodable) {
			t.Errorf("err = %v, want ErrUndecodable", err)
		}
	})
}

func TestDisconnect(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	conns := NewConnections(testDB, testEncrypter(t), Clients{})
	ctx := context.Background()
	if err := conns.Disconnect(ctx, userID, "steam"); err != nil {
		t.Fatalf("disconnect with nothing stored: %v", err)
	}
	if err := conns.Store(ctx, userID, "steam", SteamCredentials{DisplayName: "Ana"}); err != nil {
		t.Fatal(err)
	}
	if err := conns.Disconnect(ctx, userID, "steam"); err != nil {
		t.Fatal(err)
	}
	if st, err := conns.Status(ctx, userID, "steam"); err != nil || st.Connected {
		t.Errorf("status after disconnect = %+v, %v; want not connected", st, err)
	}
	if err := conns.Disconnect(ctx, userID, "nope"); err == nil {
		t.Error("disconnecting an unknown storefront succeeded")
	}
}

func TestCredentialsFlagged(t *testing.T) {
	enc := testEncrypter(t)
	encrypt := func(plain string) *string {
		ct, err := enc.Encrypt([]byte(plain))
		if err != nil {
			t.Fatal(err)
		}
		return &ct
	}
	garbage := "enc:v1:not-ciphertext"
	reachable := NewConnections(nil, enc, reachableClients(t))
	disabled := NewConnections(nil, enc, disabledClients())

	for _, tc := range []struct {
		name  string
		conns *Connections
		row   models.UserSyncConfig
		want  bool
	}{
		{"not connected", reachable, models.UserSyncConfig{Storefront: "steam"}, false},
		{"not connected, flag left set", reachable, models.UserSyncConfig{Storefront: "steam", CredentialsError: true}, false},
		{"connected, not flagged", reachable, models.UserSyncConfig{Storefront: "gog", StorefrontCredentials: encrypt(`{}`)}, false},
		{"flagged by a sync", reachable, models.UserSyncConfig{Storefront: "gog", StorefrontCredentials: encrypt(`{}`), CredentialsError: true}, true},
		{"does not decrypt", reachable, models.UserSyncConfig{Storefront: "steam", StorefrontCredentials: &garbage}, true},
		{"does not decode: the row's flag", reachable, models.UserSyncConfig{Storefront: "steam", StorefrontCredentials: encrypt(`"not an object"`)}, false},
		{"does not decode, flagged", reachable, models.UserSyncConfig{Storefront: "steam", StorefrontCredentials: encrypt(`"not an object"`), CredentialsError: true}, true},
		{"epic reachable, flagged", reachable, models.UserSyncConfig{Storefront: "epic-games-store", StorefrontCredentials: encrypt(`{}`), CredentialsError: true}, true},
		{"epic disabled, flagged", disabled, models.UserSyncConfig{Storefront: "epic-games-store", StorefrontCredentials: encrypt(`{}`), CredentialsError: true}, false},
		{"epic disabled, does not decrypt", disabled, models.UserSyncConfig{Storefront: "epic-games-store", StorefrontCredentials: &garbage}, false},
		{"amazon reachable, flagged", reachable, models.UserSyncConfig{Storefront: "amazon-games", StorefrontCredentials: encrypt(`{}`), CredentialsError: true}, true},
		{"amazon disabled, flagged", disabled, models.UserSyncConfig{Storefront: "amazon-games", StorefrontCredentials: encrypt(`{}`), CredentialsError: true}, false},
		{"other storefronts ignore the epic and amazon clients", disabled, models.UserSyncConfig{Storefront: "humble-bundle", StorefrontCredentials: encrypt(`{}`), CredentialsError: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.conns.CredentialsFlagged(tc.row); got != tc.want {
				t.Errorf("CredentialsFlagged = %v, want %v", got, tc.want)
			}
		})
	}
}

// reachableClients lets this server reach every storefront.
func reachableClients(t *testing.T) Clients {
	return Clients{Epic: epicgamesstoresvc.NewClient(t.TempDir()), Amazon: &fakeAmazonGames{}}
}

// disabledClients leaves Epic Games Store without legendary and Amazon Games
// without nile.
func disabledClients() Clients {
	return Clients{Epic: epicgamesstoresvc.NewClient(""), Amazon: &fakeAmazonGames{notInstalled: true}}
}

// A disabled storefront's status reports only whether a sign-in is stored,
// without decrypting it: a sign-in that would not decrypt is no credentials
// error, and one that would not decode is no error at all.
func TestStatusDisabled(t *testing.T) {
	ctx := context.Background()
	garbage := "enc:v1:not-ciphertext"
	for _, sf := range []string{"epic-games-store", "amazon-games"} {
		t.Run(sf+" with nothing stored", func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			st, err := NewConnections(testDB, testEncrypter(t), disabledClients()).Status(ctx, userID, sf)
			if want := (Status{Disabled: true}); err != nil || st != want {
				t.Errorf("status = %+v, %v; want %+v", st, err, want)
			}
		})
		t.Run(sf+" with a sign-in stored", func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			seedStoredSignIn(t, userID, sf, garbage)
			st, err := NewConnections(testDB, testEncrypter(t), disabledClients()).Status(ctx, userID, sf)
			if want := (Status{Connected: true, Disabled: true}); err != nil || st != want {
				t.Errorf("status = %+v, %v; want %+v", st, err, want)
			}
		})
	}
}

// A sync may start only for a reachable storefront with a sign-in stored;
// disabled is checked first, and a sign-in that does not decrypt may sync.
func TestCanSync(t *testing.T) {
	ctx := context.Background()
	garbage := "enc:v1:not-ciphertext"
	for _, tc := range []struct {
		name       string
		clients    func(t *testing.T) Clients
		storefront string
		stored     bool
		noRow      bool
		want       error
	}{
		{"connected", reachableClients, "steam", true, false, nil},
		{"no sign-in stored", reachableClients, "steam", false, false, ErrNotConnected},
		{"no config row", reachableClients, "steam", false, true, ErrNotConnected},
		{"epic reachable", reachableClients, "epic-games-store", true, false, nil},
		{"epic disabled, connected", func(*testing.T) Clients { return disabledClients() }, "epic-games-store", true, false, ErrEpicGamesStoreNotConfigured},
		{"amazon disabled, not connected", func(*testing.T) Clients { return disabledClients() }, "amazon-games", false, true, ErrAmazonGamesNotInstalled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			switch {
			case tc.stored:
				seedStoredSignIn(t, userID, tc.storefront, garbage)
			case !tc.noRow:
				if _, err := testDB.NewRaw(
					`INSERT INTO user_sync_configs (id, user_id, storefront, frequency) VALUES (gen_random_uuid(), ?, ?, 'daily')`,
					userID, tc.storefront,
				).Exec(ctx); err != nil {
					t.Fatal(err)
				}
			}
			conns := NewConnections(testDB, testEncrypter(t), tc.clients(t))
			if err := conns.CanSync(ctx, userID, tc.storefront); !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Errorf("CanSync = %v, want %v", err, tc.want)
			}
			// Schedulable returns the store's row exactly when CanSync lets
			// its sync start.
			rows, err := conns.Schedulable(ctx, func(q *bun.SelectQuery) *bun.SelectQuery { return q })
			if err != nil {
				t.Fatalf("Schedulable: %v", err)
			}
			wantRows := 0
			if tc.want == nil {
				wantRows = 1
			}
			if len(rows) != wantRows {
				t.Errorf("Schedulable returned %d rows, want %d", len(rows), wantRows)
			}
		})
	}
}
