package storefront

import (
	"context"
	"errors"
	"testing"

	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
	"github.com/drzero42/nexorious/internal/services/epicgamesstore/epictest"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// syncEpic stores stored as the user's Epic Connection and runs one library
// fetch through the adapter factory. It returns the games' external IDs, the
// Owned extras and the fetch's error.
func syncEpic(t *testing.T, conns *Connections, userID string, stored any) ([]string, []storefrontadapter.OwnedExtra, error) {
	t.Helper()
	ctx := context.Background()
	if err := conns.Store(ctx, userID, "epic-games-store", stored); err != nil {
		t.Fatal(err)
	}
	adapter, err := conns.AdapterFactory()(ctx, "epic-games-store", syncConfig(t, userID, "epic-games-store"))
	if err != nil {
		return nil, nil, err
	}
	var games []string
	if err := adapter.GetLibrary(ctx, 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			games = append(games, e.ExternalID)
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	lister, ok := adapter.(storefrontadapter.ExtraLister)
	if !ok {
		t.Fatal("the Epic adapter does not list Owned extras")
	}
	extras, err := lister.GetOwnedExtras(ctx)
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	return games, extras, nil
}

func TestAdapterFactory_EpicGamesStore(t *testing.T) {
	t.Run("a stored sign-in syncs the library and its Owned extras", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		epic := epictest.Serve(t, epicAccount)
		conns := NewConnections(testDB, testEncrypter(t), Clients{Epic: epic.Client()})
		games, extras, err := syncEpic(t, conns, userID, epic.SignIn())
		if err != nil {
			t.Fatal(err)
		}
		if len(games) != 1 || games[0] != epictest.LibraryAppName {
			t.Errorf("games = %v, want %s", games, epictest.LibraryAppName)
		}
		if len(extras) != 1 || extras[0].ExternalID != epictest.LibraryDLCAppName || extras[0].ParentExternalID != epictest.LibraryAppName {
			t.Errorf("extras = %+v, want the DLC under its game", extras)
		}
		if epic.Renewals() != 0 {
			t.Errorf("renewals = %d: a sign-in that is still good is not renewed", epic.Renewals())
		}
	})

	t.Run("a renewed sign-in replaces the stored one", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		epic := epictest.Serve(t, epicAccount)
		conns := NewConnections(testDB, testEncrypter(t), Clients{Epic: epic.Client()})
		if _, _, err := syncEpic(t, conns, userID, epic.ExpiredSignIn()); err != nil {
			t.Fatal(err)
		}
		stored := loadedAs[epicgamesstoresvc.SignIn](t, conns, userID, "epic-games-store")
		if stored.RefreshToken != epictest.RefreshRenewed || stored.DisplayName != epicAccount.DisplayName {
			t.Errorf("stored %v, want the renewed sign-in", stored)
		}
	})

	// The upgrade from a version that synced through legendary: the stored
	// value is no sign-in, so the user is asked to reconnect.
	for name, stored := range map[string]any{
		"a sign-in stored by a version that ran legendary": map[string]string{"user.json": `{"displayName":"Player","refresh_token":"legendary-token"}`},
		"a sign-in Epic no longer renews":                  epicgamesstoresvc.SignIn{RefreshToken: "ended", DisplayName: "Player"},
	} {
		t.Run(name+" is a credentials failure", func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			epic := epictest.Serve(t, epicAccount)
			conns := NewConnections(testDB, testEncrypter(t), Clients{Epic: epic.Client()})
			_, _, err := syncEpic(t, conns, userID, stored)
			bound, ok := errors.AsType[*storefrontadapter.CredentialsErrorFor](err)
			if !ok || !errors.Is(err, storefrontadapter.ErrCredentials) {
				t.Fatalf("err = %v, want a credentials failure bound to the stored sign-in", err)
			}
			if after := storedSignIn(t, userID, "epic-games-store"); bound.Credentials == nil || *bound.Credentials != after {
				t.Error("the failure is not bound to the sign-in that is stored")
			}
		})
	}
}
