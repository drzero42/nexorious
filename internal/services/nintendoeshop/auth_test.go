package nintendoeshop_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/drzero42/nexorious/internal/services/nintendoeshop"
)

func TestAuthorizeURL(t *testing.T) {
	u, err := url.Parse(nintendoeshop.AuthorizeURL("the-challenge"))
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme+"://"+u.Host+u.Path != "https://accounts.nintendo.com/connect/1.0.0/authorize" {
		t.Errorf("endpoint = %s", u)
	}
	q := u.Query()
	want := map[string]string{
		"client_id":                           "5c38e31cd085304b",
		"redirect_uri":                        "npf5c38e31cd085304b://auth",
		"response_type":                       "session_token_code",
		"session_token_code_challenge":        "the-challenge",
		"session_token_code_challenge_method": "S256",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if q.Get("scope") == "" || q.Get("state") == "" {
		t.Errorf("scope %q and state %q must be set", q.Get("scope"), q.Get("state"))
	}
}

func TestNewPKCE(t *testing.T) {
	verifier, challenge, err := nintendoeshop.NewPKCE()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(verifier))
	if challenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Errorf("challenge %q is not the S256 of the verifier", challenge)
	}
	if len(verifier) < 43 {
		t.Errorf("verifier is %d characters, PKCE wants at least 43", len(verifier))
	}
	other, _, _ := nintendoeshop.NewPKCE()
	if other == verifier {
		t.Error("two verifiers are the same")
	}
}

func TestSessionTokenCode(t *testing.T) {
	for _, tc := range []struct {
		name, link, want string
		ok               bool
	}{
		{name: "the button's link", link: "npf5c38e31cd085304b://auth#session_state=s&session_token_code=the-code&state=x", want: "the-code", ok: true},
		{name: "surrounding whitespace", link: "  npf5c38e31cd085304b://auth#session_token_code=the-code\n", want: "the-code", ok: true},
		{name: "no code", link: "npf5c38e31cd085304b://auth#state=x", ok: false},
		{name: "another app's link", link: "npf0000000000000000://auth#session_token_code=the-code", ok: false},
		{name: "a web address", link: "https://accounts.nintendo.com/#session_token_code=the-code", ok: false},
		{name: "not a link", link: "the-code", ok: false},
		{name: "empty", link: "", ok: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := nintendoeshop.SessionTokenCode(tc.link)
			if !tc.ok {
				if !errors.Is(err, nintendoeshop.ErrNotASignInLink) {
					t.Fatalf("err = %v, want ErrNotASignInLink", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestExchangeCode(t *testing.T) {
	var form url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connect/1.0.0/api/session_token" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseForm()
		form = r.PostForm
		if form.Get("session_token_code") != "good" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		_, _ = w.Write([]byte(`{"session_token":"the-session-token","code":"x"}`))
	}))
	t.Cleanup(srv.Close)
	c := nintendoeshop.NewClientWithURLs(srv.URL, srv.URL+"/graphql", srv.URL)
	ctx := context.Background()

	tok, err := c.ExchangeCode(ctx, "good", "the-verifier")
	if err != nil || tok != "the-session-token" {
		t.Fatalf("got %q, %v", tok, err)
	}
	if form.Get("client_id") != "5c38e31cd085304b" || form.Get("session_token_code_verifier") != "the-verifier" {
		t.Errorf("form = %v", form)
	}

	if _, err := c.ExchangeCode(ctx, "used", "the-verifier"); !errors.Is(err, nintendoeshop.ErrCodeRejected) {
		t.Errorf("refused code: err = %v, want ErrCodeRejected", err)
	}
}
