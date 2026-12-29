package itchio_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/drzero42/nexorious/internal/services/itchio"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

func TestAuthorizeURL(t *testing.T) {
	u, err := url.Parse(itchio.AuthorizeURL("the-challenge"))
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme+"://"+u.Host+u.Path != "https://itch.io/user/oauth" {
		t.Errorf("endpoint = %s", u)
	}
	q := u.Query()
	want := map[string]string{
		"client_id":             "9b667c92b223919d03082f8599432114",
		"scope":                 "profile:owned profile:me",
		"response_type":         "code",
		"redirect_uri":          "urn:ietf:wg:oauth:2.0:oob",
		"code_challenge":        "the-challenge",
		"code_challenge_method": "S256",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
}

func TestExchangeCode(t *testing.T) {
	var form url.Values
	var authHeader []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/token" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseForm()
		form = r.PostForm
		authHeader = r.Header.Values("Authorization")
		if form.Get("code") != "good" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"errors":["invalid code"]}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"bearer"}`))
	}))
	t.Cleanup(srv.Close)
	c := itchio.NewClientWithURL(srv.URL)

	tok, err := c.ExchangeCode(context.Background(), "good", "the-verifier")
	if err != nil {
		t.Fatalf("ExchangeCode: %v", err)
	}
	if tok != "tok" {
		t.Errorf("token = %q, want tok", tok)
	}
	for k, v := range map[string]string{
		"grant_type": "authorization_code", "code_verifier": "the-verifier",
		"redirect_uri": "urn:ietf:wg:oauth:2.0:oob", "client_id": "9b667c92b223919d03082f8599432114",
	} {
		if form.Get(k) != v {
			t.Errorf("form %s = %q, want %q", k, form.Get(k), v)
		}
	}
	if len(authHeader) != 0 {
		t.Errorf("the exchange sent an Authorization header: %q", authHeader)
	}

	if _, err := c.ExchangeCode(context.Background(), "used", "the-verifier"); !errors.Is(err, itchio.ErrCodeRejected) {
		t.Errorf("rejected code: err = %v, want ErrCodeRejected", err)
	}
}

func TestUsername(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/profile" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"errors":["invalid key"]}`))
			return
		}
		_, _ = w.Write([]byte(`{"user":{"id":7,"username":"player1","display_name":"Player One"}}`))
	}))
	t.Cleanup(srv.Close)
	c := itchio.NewClientWithURL(srv.URL)

	name, err := c.Username(context.Background(), "tok")
	if err != nil || name != "player1" {
		t.Fatalf("Username = %q, %v; want player1", name, err)
	}
	if _, err := c.Username(context.Background(), "revoked"); !errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Errorf("revoked token: err = %v, want ErrCredentials", err)
	}
}

func TestPageURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://dev.itch.io/game":         true,
		"https://itch.io/game":             true,
		"http://dev.itch.io/game":          false,
		"https://evil.example/dev.itch.io": false,
		"https://notitch.io/game":          false,
		"https://user@dev.itch.io/game":    false,
		"javascript:alert(1)":              false,
		"":                                 false,
	} {
		if _, got := itchio.PageURL(raw); got != ok {
			t.Errorf("PageURL(%q) ok = %v, want %v", raw, got, ok)
		}
	}
}
