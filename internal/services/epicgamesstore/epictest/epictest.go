// Package epictest stands a fake Epic in for tests in any package: an HTTP
// server that answers the requests a sign-in and a sync make, and the options
// that point the Epic client at it.
//
// It signs in with CodeGood and renews RefreshGood, as the account it was
// started with. Its library is one game, LibraryAppName, with one DLC,
// LibraryDLCAppName; the game has no achievements and its namespace no
// offers.
package epictest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	epicgames "github.com/drzero42/go-epicgames"

	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
)

// The authorization codes the fake Epic knows. Any other code is refused as
// Epic refuses one it does not know.
const (
	// CodeGood signs in.
	CodeGood = "good-code"
	// CodeBroken gets an answer that is not Epic's: a sign-in broken for
	// another reason than the code.
	CodeBroken = "broken-code"
	// CodeHang gets no answer until the request is cancelled.
	CodeHang = "hang-code"
)

// The refresh tokens the fake Epic knows. Any other is refused.
const (
	// RefreshGood is the refresh token of a sign-in made with CodeGood. A
	// renewal gives RefreshRenewed.
	RefreshGood = "good-refresh-token"
	// RefreshRenewed is the refresh token of a renewed sign-in.
	RefreshRenewed = "renewed-refresh-token"
)

// The library the fake Epic lists.
const (
	LibraryAppName    = "racer-app"
	LibraryTitle      = "Racer"
	LibraryNamespace  = "racer-ns"
	LibraryDLCAppName = "racer-dlc-app"
	LibraryDLCTitle   = "Racer: Night Tracks"
)

const (
	gameItemID = "racer-item"
	dlcItemID  = "racer-dlc-item"
)

// Account is the account the fake Epic signs in as.
type Account struct {
	DisplayName string
	AccountID   string
}

// Epic is a running fake Epic.
type Epic struct {
	account Account
	opts    []epicgamesstoresvc.Option

	mu       sync.Mutex
	codes    []string
	renewals int
}

// Serve starts a fake Epic that signs in as account, stopped when the test
// ends.
func Serve(t testing.TB, account Account) *Epic {
	t.Helper()
	e := &Epic{account: account}
	srv := httptest.NewServer(http.HandlerFunc(e.serve))
	t.Cleanup(srv.Close)
	e.opts = []epicgamesstoresvc.Option{
		epicgames.WithEndpoints(epicgames.Endpoints{
			Account: srv.URL, Launcher: srv.URL, Library: srv.URL, Entitlement: srv.URL,
			Catalog: srv.URL, Store: srv.URL + "/graphql", Web: srv.URL,
		}),
		epicgames.WithRateLimitPatience(0),
	}
	for _, s := range []epicgames.Service{
		epicgames.ServiceAccount, epicgames.ServiceLauncher, epicgames.ServiceLibrary,
		epicgames.ServiceEntitlement, epicgames.ServiceCatalog, epicgames.ServiceStore,
	} {
		e.opts = append(e.opts, epicgames.WithPace(s, 0))
	}
	return e
}

// Client returns an Epic client that talks to the fake.
func (e *Epic) Client() *epicgamesstoresvc.Client {
	return epicgamesstoresvc.NewClient(e.opts...)
}

// Codes returns the authorization codes the fake was asked to sign in with.
func (e *Epic) Codes() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.codes...)
}

// Renewals returns how many sign-ins the fake renewed.
func (e *Epic) Renewals() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.renewals
}

// SignIn returns a sign-in as a connect with CodeGood stores it: good for a
// day and a half, so a sync does not renew it.
func (e *Epic) SignIn() epicgamesstoresvc.SignIn {
	return e.signIn("access-token", RefreshGood, 36*time.Hour)
}

// ExpiredSignIn returns the sign-in of SignIn with an access token that has
// run out, so a sync renews it first.
func (e *Epic) ExpiredSignIn() epicgamesstoresvc.SignIn {
	return e.signIn("expired-access-token", RefreshGood, -time.Hour)
}

func (e *Epic) signIn(access, refresh string, lifetime time.Duration) epicgamesstoresvc.SignIn {
	now := time.Now().UTC().Truncate(time.Millisecond)
	return epicgamesstoresvc.SignIn{
		AccessToken:      access,
		ExpiresAt:        now.Add(lifetime),
		TokenType:        "bearer",
		RefreshToken:     refresh,
		RefreshExpiresAt: now.Add(365 * 24 * time.Hour),
		AccountID:        e.account.AccountID,
		DisplayName:      e.account.DisplayName,
	}
}

func (e *Epic) serve(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/account/api/oauth/token":
		e.token(w, r)
	case strings.HasPrefix(r.URL.Path, "/launcher/api/public/assets/"):
		answer(w, http.StatusOK, []map[string]any{
			{"appName": LibraryAppName, "namespace": LibraryNamespace, "catalogItemId": gameItemID},
			{"appName": LibraryDLCAppName, "namespace": LibraryNamespace, "catalogItemId": dlcItemID},
		})
	case r.URL.Path == "/graphql":
		e.graphql(w, r)
	case strings.HasSuffix(r.URL.Path, "/offers"):
		answer(w, http.StatusOK, map[string]any{
			"elements": []any{},
			"paging":   map[string]int{"start": 0, "count": 1000, "total": 0},
		})
	default:
		http.NotFound(w, r)
	}
}

func (e *Epic) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		code := r.PostForm.Get("code")
		e.mu.Lock()
		e.codes = append(e.codes, code)
		e.mu.Unlock()
		switch code {
		case CodeGood:
			answer(w, http.StatusOK, e.SignIn())
		case CodeBroken:
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("<html>bad gateway</html>")) //nolint:errcheck // a test server's answer
		case CodeHang:
			<-r.Context().Done()
		default:
			answer(w, http.StatusBadRequest, map[string]any{
				"errorCode":        "errors.com.epicgames.account.oauth.authorization_code_not_found",
				"errorMessage":     "Sorry the authorization code you supplied was not found. It is possible that it was no longer valid",
				"numericErrorCode": 18059,
			})
		}
	case "refresh_token":
		if token := r.PostForm.Get("refresh_token"); token != RefreshGood && token != RefreshRenewed {
			answer(w, http.StatusBadRequest, map[string]any{
				"errorCode":        "errors.com.epicgames.account.auth_token.invalid_refresh_token",
				"errorMessage":     "Sorry the refresh token is invalid",
				"numericErrorCode": 18036,
			})
			return
		}
		e.mu.Lock()
		e.renewals++
		e.mu.Unlock()
		answer(w, http.StatusOK, e.signIn("renewed-access-token", RefreshRenewed, 36*time.Hour))
	default:
		http.Error(w, "unknown grant type", http.StatusBadRequest)
	}
}

// graphql answers the store's library list; any other query gets an error.
func (e *Epic) graphql(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !strings.Contains(req.Query, "libraryItems") {
		answer(w, http.StatusOK, map[string]any{"errors": []map[string]any{{"message": "the fake Epic does not answer this query"}}})
		return
	}
	record := func(app, item, title, mainGame string) map[string]any {
		catalogItem := map[string]any{
			"id": item, "namespace": LibraryNamespace, "title": title,
			"categories":   []map[string]string{{"path": "games"}, {"path": "applications"}},
			"mainGameItem": nil,
		}
		if mainGame != "" {
			catalogItem["mainGameItem"] = map[string]string{"id": mainGame}
		}
		return map[string]any{
			"namespace": LibraryNamespace, "catalogItemId": item, "appName": app,
			"acquisitionDate": "2026-01-02T15:04:05.678Z",
			"catalogItem":     catalogItem,
			"achievements":    nil,
		}
	}
	answer(w, http.StatusOK, map[string]any{"data": map[string]any{"Library": map[string]any{"libraryItems": map[string]any{
		"records": []any{
			record(LibraryAppName, gameItemID, LibraryTitle, ""),
			record(LibraryDLCAppName, dlcItemID, LibraryDLCTitle, gameItemID),
		},
		"responseMetadata": map[string]any{"nextCursor": nil, "stateToken": "state"},
	}}}})
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) //nolint:errcheck // a test server's answer
}
