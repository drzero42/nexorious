package amazongames_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	goamazon "github.com/drzero42/go-amazongames"

	"github.com/drzero42/nexorious/internal/services/amazongames"
	"github.com/drzero42/nexorious/internal/services/amazongames/amazontest"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

var account = amazontest.Account{GivenName: "Ama", AccountID: "amzn1.account.X"}

// collect runs GetLibrary and returns every batch it delivered.
func collect(t *testing.T, a storefrontadapter.Adapter, batchSize int) ([][]storefrontadapter.ExternalGameEntry, error) {
	t.Helper()
	var batches [][]storefrontadapter.ExternalGameEntry
	err := a.GetLibrary(context.Background(), batchSize, func(b []storefrontadapter.ExternalGameEntry) error {
		batches = append(batches, slices.Clone(b))
		return nil
	})
	return batches, err
}

func ids(batches [][]storefrontadapter.ExternalGameEntry) [][]string {
	out := make([][]string, 0, len(batches))
	for _, b := range batches {
		row := make([]string, 0, len(b))
		for _, e := range b {
			row = append(row, e.ExternalID)
		}
		out = append(out, row)
	}
	return out
}

func products(ids ...string) []amazontest.Product {
	out := make([]amazontest.Product, len(ids))
	for i, id := range ids {
		out[i] = amazontest.Product{ID: id, Title: "Game " + id}
	}
	return out
}

// The library is read whole, over as many pages as Amazon gives it in, and
// handed on in batches of the size asked for.
func TestAdapter_PagesAndBatches(t *testing.T) {
	for _, tc := range []struct {
		name  string
		pages [][]amazontest.Product
		want  [][]string
	}{
		{"nothing owned", [][]amazontest.Product{{}}, [][]string{}},
		{"one game", [][]amazontest.Product{products("p1")}, [][]string{{"p1"}}},
		{"three pages", [][]amazontest.Product{products("p1", "p2", "p3"), products("p4"), products("p5")}, [][]string{{"p1", "p2"}, {"p3", "p4"}, {"p5"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			amazon := amazontest.Serve(t, account)
			amazon.SetPages(tc.pages...)
			batches, err := collect(t, amazongames.NewAdapter(amazon.Client(), "u1", amazon.SignIn(), nil), 2)
			if err != nil {
				t.Fatalf("GetLibrary: %v", err)
			}
			if got := ids(batches); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("batches = %v, want %v", got, tc.want)
			}
		})
	}
}

// One game per product, the first entitlement's title winning; a product
// without a title is named after its id.
func TestAdapter_MapsEntitlements(t *testing.T) {
	amazon := amazontest.Serve(t, account)
	amazon.SetPages(
		[]amazontest.Product{{ID: "p1", Title: " Game "}, {ID: "p2", Title: "  "}},
		[]amazontest.Product{{ID: "p1", Title: "Game again"}},
	)
	batches, err := collect(t, amazongames.NewAdapter(amazon.Client(), "u1", amazon.SignIn(), nil), 10)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(id, title string) storefrontadapter.ExternalGameEntry {
		return storefrontadapter.ExternalGameEntry{ExternalID: id, Title: title, Platforms: []string{"pc-windows"}, OwnershipStatus: "owned"}
	}
	want := [][]storefrontadapter.ExternalGameEntry{{entry("p1", "Game"), entry("p2", "Amazon product p2")}}
	if !reflect.DeepEqual(batches, want) {
		t.Errorf("batches = %+v, want %+v", batches, want)
	}
}

// A failure anywhere in the read returns before any batch, so the worker's
// removal sweep never runs over a partial library, and the kind of failure is
// told by what Amazon answered.
func TestAdapter_FailureDeliversNoBatch(t *testing.T) {
	// onPage answers the library request of page n (from 1) with status.
	onPage := func(n, status int) func(*amazontest.Amazon) {
		return func(a *amazontest.Amazon) {
			asked := 0
			a.Intercept(func(w http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path != amazontest.PathLibrary {
					return false
				}
				if asked++; asked != n {
					return false
				}
				amazontest.Answer(w, status, map[string]string{"__type": "SomeException"})
				return true
			})
		}
	}
	for _, tc := range []struct {
		name   string
		setUp  func(*amazontest.Amazon)
		signIn func(*amazontest.Amazon) amazongames.SignIn // nil: SignIn
		want   error                                       // nil: neither a credentials nor a rate-limit failure
	}{
		{name: "the last page fails", setUp: onPage(2, http.StatusInternalServerError)},
		{name: "rate limited", setUp: onPage(2, http.StatusTooManyRequests), want: storefrontadapter.ErrRateLimited},
		{name: "a product id is padded", setUp: func(a *amazontest.Amazon) { a.SetPages(products("p1", "p1 ")) }},
		{name: "an entitlement without a product id", setUp: func(a *amazontest.Amazon) { a.SetPages(products("p1", "")) }},
		{
			name: "renewing fails on Amazon's side",
			setUp: func(a *amazontest.Amazon) {
				a.Intercept(func(w http.ResponseWriter, r *http.Request) bool {
					if r.URL.Path != amazontest.PathRenew {
						return false
					}
					http.Error(w, "down", http.StatusServiceUnavailable)
					return true
				})
			},
			signIn: (*amazontest.Amazon).ExpiredSignIn,
		},
		{
			name: "Amazon no longer renews the sign-in",
			signIn: func(a *amazontest.Amazon) amazongames.SignIn {
				s := a.ExpiredSignIn()
				s.RefreshToken = "Atnr|ended"
				return s
			},
			want: storefrontadapter.ErrCredentials,
		},
		{
			name:  "Amazon refuses the access token and no longer renews",
			setUp: func(a *amazontest.Amazon) { a.EndAccess(amazontest.AccessGood) },
			signIn: func(a *amazontest.Amazon) amazongames.SignIn {
				s := a.SignIn()
				s.RefreshToken = "Atnr|ended"
				return s
			},
			want: storefrontadapter.ErrCredentials,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			amazon := amazontest.Serve(t, account)
			amazon.SetPages(products("p1"), products("p2"))
			if tc.setUp != nil {
				tc.setUp(amazon)
			}
			signIn := amazon.SignIn()
			if tc.signIn != nil {
				signIn = tc.signIn(amazon)
			}
			batches, err := collect(t, amazongames.NewAdapter(amazon.Client(), "u1", signIn, nil), 1)
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, kind := range []error{storefrontadapter.ErrCredentials, storefrontadapter.ErrRateLimited} {
				if got := errors.Is(err, kind); got != (kind == tc.want) {
					t.Errorf("errors.Is(%v, %v) = %v", err, kind, got)
				}
			}
			if strings.Contains(err.Error(), "Atn") {
				t.Errorf("the error carries a token: %v", err)
			}
			if len(batches) != 0 {
				t.Errorf("delivered %d batches before failing", len(batches))
			}
		})
	}
}

// A server name that does not resolve is the sync's name-lookup failure.
func TestAdapter_NameLookupFailure(t *testing.T) {
	client := amazongames.NewClient(goamazon.WithEndpoints(goamazon.Endpoints{Library: "http://amazon.invalid"}))
	_, err := collect(t, amazongames.NewAdapter(client, "u1", amazontest.Serve(t, account).SignIn(), nil), 10)
	if !errors.Is(err, storefrontadapter.ErrNameLookup) {
		t.Errorf("err = %v, want ErrNameLookup", err)
	}
}

// A sign-in without a refresh token, as nile's user data decodes to, is a
// credentials failure Amazon is not asked about.
func TestAdapter_NoRefreshToken(t *testing.T) {
	amazon := amazontest.Serve(t, account)
	amazon.Intercept(func(_ http.ResponseWriter, r *http.Request) bool {
		t.Errorf("Amazon was asked: %s", r.URL.Path)
		return false
	})
	signIn := amazon.SignIn()
	signIn.RefreshToken = ""
	if _, err := collect(t, amazongames.NewAdapter(amazon.Client(), "u1", signIn, nil), 10); !errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Errorf("err = %v, want ErrCredentials", err)
	}
}

// A sign-in is renewed when its access token has run out, or when Amazon
// refuses it early, and the renewed one is handed over before any batch. A
// failed store does not fail the sync.
func TestAdapter_Renewal(t *testing.T) {
	for _, tc := range []struct {
		name    string
		signIn  func(*amazontest.Amazon) amazongames.SignIn
		saveErr error
		want    []string
	}{
		{"still good", (*amazontest.Amazon).SignIn, nil, []string{"batch"}},
		{"run out", (*amazontest.Amazon).ExpiredSignIn, nil, []string{"save " + amazontest.AccessRenewed, "batch"}},
		{"refused early", func(a *amazontest.Amazon) amazongames.SignIn {
			a.EndAccess(amazontest.AccessGood)
			return a.SignIn()
		}, nil, []string{"save " + amazontest.AccessRenewed, "batch"}},
		{"storing fails", (*amazontest.Amazon).ExpiredSignIn, errors.New("db down"), []string{"save " + amazontest.AccessRenewed, "batch"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			amazon := amazontest.Serve(t, account)
			var events []string
			a := amazongames.NewAdapter(amazon.Client(), "u1", tc.signIn(amazon), func(s amazongames.SignIn) error {
				if s.RefreshToken != amazontest.RefreshGood || s.GivenName != account.GivenName {
					t.Errorf("the renewed sign-in is not whole: %v", s)
				}
				events = append(events, "save "+s.AccessToken)
				return tc.saveErr
			})
			err := a.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error {
				events = append(events, "batch")
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(events, tc.want) {
				t.Errorf("events = %v, want %v", events, tc.want)
			}
		})
	}
}

// A renewed sign-in is handed over even when the library then fails.
func TestAdapter_RenewedSignInKeptOnFailure(t *testing.T) {
	amazon := amazontest.Serve(t, account)
	amazon.Intercept(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != amazontest.PathLibrary {
			return false
		}
		http.Error(w, "down", http.StatusInternalServerError)
		return true
	})
	saved := 0
	a := amazongames.NewAdapter(amazon.Client(), "u1", amazon.ExpiredSignIn(), func(amazongames.SignIn) error { saved++; return nil })
	if _, err := collect(t, a, 10); err == nil {
		t.Fatal("expected an error")
	}
	if saved != 1 {
		t.Errorf("saved %d times, want 1", saved)
	}
}

// SignOut renews first when it has to, since Amazon signs a device out only
// with an access token that works.
func TestClient_SignOut(t *testing.T) {
	for _, tc := range []struct {
		name         string
		signIn       func(*amazontest.Amazon) amazongames.SignIn
		wantToken    string // empty: the sign-out fails
		wantRenewals int
	}{
		{"still good", (*amazontest.Amazon).SignIn, amazontest.AccessGood, 0},
		{"run out", (*amazontest.Amazon).ExpiredSignIn, amazontest.AccessRenewed, 1},
		{"refused early", func(a *amazontest.Amazon) amazongames.SignIn {
			a.EndAccess(amazontest.AccessGood)
			return a.SignIn()
		}, amazontest.AccessRenewed, 1},
		{"no longer renewed", func(*amazontest.Amazon) amazongames.SignIn { return amazongames.SignIn{RefreshToken: "Atnr|ended"} }, "", 0},
		{"no refresh token", func(*amazontest.Amazon) amazongames.SignIn { return amazongames.SignIn{} }, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			amazon := amazontest.Serve(t, account)
			err := amazon.Client().SignOut(context.Background(), tc.signIn(amazon))
			if (err != nil) != (tc.wantToken == "") {
				t.Fatalf("err = %v", err)
			}
			var want []string
			if tc.wantToken != "" {
				want = []string{tc.wantToken}
			}
			if got := amazon.SignedOut(); !reflect.DeepEqual(got, want) {
				t.Errorf("signed out with %v, want %v", got, want)
			}
			if got := amazon.Renewals(); got != tc.wantRenewals {
				t.Errorf("renewals = %d, want %d", got, tc.wantRenewals)
			}
		})
	}
}

// Authenticate names the device, and tells a code Amazon refused from Amazon
// failing to answer as expected.
func TestClient_Authenticate(t *testing.T) {
	t.Run("signs in", func(t *testing.T) {
		amazon := amazontest.Serve(t, account)
		client := amazon.Client()
		pending, address := client.StartSignIn()
		if !strings.HasPrefix(address, "https://www.amazon.com/ap/signin?") {
			t.Errorf("sign-in address = %q", address)
		}
		signIn, err := client.Authenticate(context.Background(), pending, amazontest.CodeGood)
		if err != nil {
			t.Fatal(err)
		}
		if signIn.GivenName != account.GivenName || signIn.RefreshToken != amazontest.RefreshGood {
			t.Errorf("sign-in = %v", signIn)
		}
		want := []amazontest.Registration{{
			Code: amazontest.CodeGood, DeviceName: "Nexorious",
			DeviceSerial: pending.DeviceSerial, ClientID: pending.ClientID, CodeVerifier: pending.CodeVerifier,
		}}
		if got := amazon.Registrations(); !reflect.DeepEqual(got, want) {
			t.Errorf("registrations = %+v, want %+v", got, want)
		}
	})
	for status, want := range map[int]error{
		http.StatusBadRequest:          amazongames.ErrCodeRejected, // the fake's own refusal
		http.StatusTooManyRequests:     nil,
		http.StatusInternalServerError: nil,
	} {
		t.Run(fmt.Sprintf("answered %d", status), func(t *testing.T) {
			amazon := amazontest.Serve(t, account)
			if want == nil {
				amazon.Intercept(func(w http.ResponseWriter, _ *http.Request) bool {
					w.WriteHeader(status)
					return true
				})
			}
			client := amazon.Client()
			pending, _ := client.StartSignIn()
			_, err := client.Authenticate(context.Background(), pending, "bad-code")
			if err == nil || errors.Is(err, amazongames.ErrCodeRejected) != (want != nil) {
				t.Errorf("err = %v, want code rejected: %v", err, want != nil)
			}
			if err != nil && strings.Contains(err.Error(), "bad-code") {
				t.Errorf("the error carries the code: %v", err)
			}
		})
	}
}
