package epicgamesstore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// catalogSession is a session signed in with access token token whose
// catalog is handler.
func catalogSession(t *testing.T, token string, handler http.HandlerFunc) *session {
	t.Helper()
	s := openTestSession(t)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s.catalogURL = srv.URL
	if err := os.MkdirAll(s.legendaryDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	user := `{"displayName":"Player","refresh_token":"r","access_token":"` + token + `"}`
	if err := os.WriteFile(filepath.Join(s.legendaryDir(), userJSONFile), []byte(user), 0o600); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSessionNamespaceOffers_SendsTheAccessTokenAndReadsEveryPage(t *testing.T) {
	// Three offers, served at most two a page whatever count asks for.
	all := []string{"o1", "o2", "o3"}
	s := catalogSession(t, "tok123", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/catalog/api/shared/namespace/ns1/offers" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "bearer tok123" {
			t.Errorf("Authorization = %q, want bearer tok123", got)
		}
		start, _ := strconv.Atoi(r.URL.Query().Get("start"))
		end := min(start+2, len(all))
		fmt.Fprintf(w, `{"elements":[`)
		for i, id := range all[start:end] {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			fmt.Fprintf(w, `{"id":%q,"title":"T","offerType":"BASE_GAME","status":"ACTIVE"}`, id)
		}
		fmt.Fprintf(w, `],"paging":{"start":%d,"count":2,"total":%d}}`, start, len(all))
	})
	got, err := s.NamespaceOffers(context.Background(), "ns1")
	if err != nil {
		t.Fatalf("NamespaceOffers: %v", err)
	}
	var ids []string
	for _, o := range got {
		ids = append(ids, o.ID)
	}
	if fmt.Sprint(ids) != "[o1 o2 o3]" {
		t.Errorf("offers = %v, want o1 o2 o3", ids)
	}
	if got[0].Title != "T" || got[0].OfferType != "BASE_GAME" || got[0].Status != "ACTIVE" {
		t.Errorf("offer = %+v", got[0])
	}
}

// Epic refusing the token, rate-limiting it or failing are told apart, since
// the lookups end on the first two and go on after the third.
func TestSessionNamespaceOffers_ClassifiesEpicsRefusals(t *testing.T) {
	for _, tc := range []struct {
		status      int
		refused     bool
		rateLimited bool
	}{
		{http.StatusUnauthorized, true, false},
		{http.StatusForbidden, true, false},
		{http.StatusTooManyRequests, false, true},
		{http.StatusInternalServerError, false, false},
	} {
		t.Run(strconv.Itoa(tc.status), func(t *testing.T) {
			s := catalogSession(t, "tok", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
			})
			_, err := s.NamespaceOffers(context.Background(), "ns1")
			if err == nil {
				t.Fatal("err = nil")
			}
			if got := errors.Is(err, errCatalogRefused); got != tc.refused {
				t.Errorf("refused = %v, want %v (err %v)", got, tc.refused, err)
			}
			if got := errors.Is(err, storefrontadapter.ErrRateLimited); got != tc.rateLimited {
				t.Errorf("rate-limited = %v, want %v (err %v)", got, tc.rateLimited, err)
			}
		})
	}
}

// A user.json without an access token asks Epic nothing: there is no token
// to send.
func TestSessionNamespaceOffers_WithoutAnAccessTokenIsRefused(t *testing.T) {
	s := catalogSession(t, "", func(http.ResponseWriter, *http.Request) {
		t.Error("catalog asked without a token")
	})
	if _, err := s.NamespaceOffers(context.Background(), "ns1"); !errors.Is(err, errCatalogRefused) {
		t.Errorf("err = %v, want errCatalogRefused", err)
	}
}
