package gog

import (
	"context"
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeGOGClient satisfies clientInterface without making real HTTP calls.
type fakeGOGClient struct {
	refreshResult  *TokenResponse
	refreshErr     error
	libraryErr     error
	libraryEntries []storefrontadapter.ExternalGameEntry

	extras    []storefrontadapter.OwnedExtra
	extrasErr error

	extrasAccessToken     string
	refreshCalled         bool
	getLibraryCalled      bool
	refreshInput          string
	getLibraryAccessToken string
}

func (f *fakeGOGClient) RefreshToken(_ context.Context, refreshToken string) (*TokenResponse, error) {
	f.refreshCalled = true
	f.refreshInput = refreshToken
	return f.refreshResult, f.refreshErr
}

func (f *fakeGOGClient) GetLibrary(_ context.Context, accessToken string, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	f.getLibraryCalled = true
	f.getLibraryAccessToken = accessToken
	if f.libraryErr != nil {
		return f.libraryErr
	}
	if len(f.libraryEntries) > 0 {
		return onBatch(f.libraryEntries)
	}
	return nil
}

func (f *fakeGOGClient) GetOwnedExtras(_ context.Context, accessToken string) ([]storefrontadapter.OwnedExtra, error) {
	f.extrasAccessToken = accessToken
	return f.extras, f.extrasErr
}

func ownedExtrasOf(t *testing.T, a storefrontadapter.Adapter) ([]storefrontadapter.OwnedExtra, error) {
	t.Helper()
	lister, ok := a.(storefrontadapter.ExtraLister)
	if !ok {
		t.Fatal("the GOG adapter is not an ExtraLister")
	}
	return lister.GetOwnedExtras(context.Background())
}

// The Owned extras are fetched with a freshly refreshed access token, and the
// rotated refresh token is stored, as for the library.
func TestGOGAdapter_OwnedExtrasRefreshTokenFirst(t *testing.T) {
	want := []storefrontadapter.OwnedExtra{{ExternalID: "11", ParentExternalID: "10"}}
	fake := &fakeGOGClient{
		refreshResult: &TokenResponse{AccessToken: "new-access", RefreshToken: "new-refresh"},
		extras:        want,
	}
	var stored string
	a := NewAdapter(fake, "old-refresh", func(r string) error { stored = r; return nil })
	got, err := ownedExtrasOf(t, a)
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	if len(got) != 1 || got[0].ExternalID != "11" {
		t.Errorf("extras = %+v, want %+v", got, want)
	}
	if fake.refreshInput != "old-refresh" || fake.extrasAccessToken != "new-access" {
		t.Errorf("refreshed %q and listed with %q, want old-refresh and new-access", fake.refreshInput, fake.extrasAccessToken)
	}
	if stored != "new-refresh" {
		t.Errorf("stored refresh token %q, want new-refresh", stored)
	}
}

// A sync lists the library, then the Owned extras: the second refresh uses
// the refresh token the first one returned, as GOG may have rotated it.
func TestGOGAdapter_SecondFetchRefreshesTheRotatedToken(t *testing.T) {
	fake := &fakeGOGClient{refreshResult: &TokenResponse{AccessToken: "a", RefreshToken: "rotated"}}
	a := NewAdapter(fake, "stored", nil)
	if err := a.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if _, err := ownedExtrasOf(t, a); err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	if fake.refreshInput != "rotated" {
		t.Errorf("second refresh used %q, want rotated", fake.refreshInput)
	}
}

// An expired sign-in, at the refresh or at the owned list, is a credentials
// failure; any other failure is returned as it is.
func TestGOGAdapter_OwnedExtrasErrors(t *testing.T) {
	ok := &TokenResponse{AccessToken: "a", RefreshToken: "r"}
	transient := errors.New("connection reset")
	for name, tc := range map[string]struct {
		fake      *fakeGOGClient
		wantCreds bool
	}{
		"refresh expired":    {fake: &fakeGOGClient{refreshErr: ErrGOGAuthExpired}, wantCreds: true},
		"owned list expired": {fake: &fakeGOGClient{refreshResult: ok, extrasErr: ErrGOGAuthExpired}, wantCreds: true},
		"lookup failed":      {fake: &fakeGOGClient{refreshResult: ok, extrasErr: transient}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ownedExtrasOf(t, NewAdapter(tc.fake, "old", nil))
			if err == nil || got != nil {
				t.Fatalf("got %+v, %v; want an error and no list", got, err)
			}
			if errors.Is(err, storefrontadapter.ErrCredentials) != tc.wantCreds {
				t.Errorf("err = %v, credentials failure = %v, want %v", err, !tc.wantCreds, tc.wantCreds)
			}
		})
	}
}

func TestGOGAdapter_RefreshesTokenBeforeFetch(t *testing.T) {
	fake := &fakeGOGClient{
		refreshResult: &TokenResponse{AccessToken: "new-access", RefreshToken: "new-refresh"},
	}
	a := NewAdapter(fake, "old-refresh", nil)

	if err := a.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !fake.refreshCalled {
		t.Error("expected RefreshToken to be called")
	}
	if fake.refreshInput != "old-refresh" {
		t.Errorf("expected refresh input 'old-refresh', got %q", fake.refreshInput)
	}
	if fake.getLibraryAccessToken != "new-access" {
		t.Errorf("expected GetLibrary called with 'new-access', got %q", fake.getLibraryAccessToken)
	}
}

func TestGOGAdapter_CallsOnNewTokensAfterRefresh(t *testing.T) {
	fake := &fakeGOGClient{
		refreshResult: &TokenResponse{AccessToken: "new-access", RefreshToken: "new-refresh"},
	}
	var gotRefresh string
	onNewTokens := func(refresh string) error {
		gotRefresh = refresh
		return nil
	}
	a := NewAdapter(fake, "old-refresh", onNewTokens)

	if err := a.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotRefresh != "new-refresh" {
		t.Errorf("onNewTokens got %q, want 'new-refresh'", gotRefresh)
	}
}

func TestGOGAdapter_AuthExpiredReturnsCredentialsError(t *testing.T) {
	fake := &fakeGOGClient{refreshErr: ErrGOGAuthExpired}
	a := NewAdapter(fake, "expired-refresh", nil)

	err := a.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil })
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Errorf("expected ErrCredentials, got %v", err)
	}
	if fake.getLibraryCalled {
		t.Error("expected GetLibrary not to be called on auth failure")
	}
}

func TestGOGAdapter_TransientRefreshErrorPropagates(t *testing.T) {
	transientErr := errors.New("connection refused")
	fake := &fakeGOGClient{refreshErr: transientErr}
	a := NewAdapter(fake, "old-refresh", nil)

	err := a.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil })
	if !errors.Is(err, transientErr) {
		t.Errorf("expected transient error to propagate, got %v", err)
	}
	if errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Error("expected non-credentials error for transient failure")
	}
}

func TestGOGAdapter_OnNewTokensFailureDoesNotAbortFetch(t *testing.T) {
	fake := &fakeGOGClient{
		refreshResult: &TokenResponse{AccessToken: "new-access", RefreshToken: "new-refresh"},
	}
	onNewTokens := func(_ string) error {
		return errors.New("db write failed")
	}
	a := NewAdapter(fake, "old-refresh", onNewTokens)

	if err := a.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
		t.Fatalf("expected no error when persist fails, got %v", err)
	}
	if !fake.getLibraryCalled {
		t.Error("expected GetLibrary to still be called after persist failure")
	}
}
