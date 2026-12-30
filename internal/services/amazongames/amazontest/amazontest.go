// Package amazontest stands a fake Amazon in for tests in any package: an
// HTTP server that answers the requests a sign-in, a sync and a sign-out make,
// and an Amazon Games client that talks to it.
//
// It signs in with CodeGood, renews RefreshGood, and signs out a device whose
// access token it gave and has not ended. Its library is one game,
// LibraryProductID, until SetPages says otherwise.
package amazontest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	goamazon "github.com/drzero42/go-amazongames"

	amazongamessvc "github.com/drzero42/nexorious/internal/services/amazongames"
)

// CodeGood is the authorization code the fake Amazon signs in with. Any other
// is refused as Amazon refuses one it does not know.
const CodeGood = "ANgoodcode"

// Landing is the address the browser lands on after signing in, holding
// CodeGood.
const Landing = "https://www.amazon.com/?openid.oa2.authorization_code=" + CodeGood + "&openid.mode=id_res"

// The tokens the fake Amazon knows.
const (
	// RefreshGood is the refresh token of every sign-in, before and after a
	// renewal: Amazon gives no new one. Any other is refused.
	RefreshGood = "Atnr|good-refresh-token"
	// AccessGood is the access token of a new sign-in.
	AccessGood = "Atna|access-token"
	// AccessRenewed is the access token a renewal gives.
	AccessRenewed = "Atna|renewed-access-token"
)

// The library the fake Amazon starts with.
const (
	LibraryProductID = "amzn1.adg.product.racer"
	LibraryTitle     = "Racer"
)

// The paths the fake Amazon answers, for Intercept.
const (
	PathRegister   = "/auth/register"
	PathRenew      = "/auth/token"
	PathDeregister = "/auth/deregister"
	PathLibrary    = "/api/distribution/entitlements"
)

// Account is the account the fake Amazon signs in as.
type Account struct {
	GivenName string
	AccountID string
}

// Product is a product the account owns.
type Product struct{ ID, Title string }

// Registration is a device the fake Amazon registered.
type Registration struct{ Code, DeviceName, DeviceSerial, ClientID, CodeVerifier string }

// Amazon is a running fake Amazon.
type Amazon struct {
	account Account
	opts    []amazongamessvc.Option

	mu            sync.Mutex
	pages         [][]Product
	ended         map[string]bool
	registrations []Registration
	renewals      int
	signedOut     []string
	intercept     func(w http.ResponseWriter, r *http.Request) bool
}

// Serve starts a fake Amazon that signs in as account, stopped when the test
// ends.
func Serve(t testing.TB, account Account) *Amazon {
	t.Helper()
	a := &Amazon{
		account: account,
		pages:   [][]Product{{{ID: LibraryProductID, Title: LibraryTitle}}},
		ended:   map[string]bool{},
	}
	srv := httptest.NewServer(http.HandlerFunc(a.serve))
	t.Cleanup(srv.Close)
	a.opts = []amazongamessvc.Option{
		goamazon.WithEndpoints(goamazon.Endpoints{SignIn: srv.URL, Library: srv.URL}),
		goamazon.WithRateLimitPatience(0),
		goamazon.WithPace(goamazon.ServiceSignIn, 0),
		goamazon.WithPace(goamazon.ServiceLibrary, 0),
	}
	return a
}

// Client returns an Amazon Games client that talks to the fake.
func (a *Amazon) Client() *amazongamessvc.Client {
	return amazongamessvc.NewClient(a.opts...)
}

// SetPages replaces the library, one page of the answer per argument.
func (a *Amazon) SetPages(pages ...[]Product) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pages = pages
}

// EndAccess makes Amazon refuse the access token before its time.
func (a *Amazon) EndAccess(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ended[token] = true
}

// Intercept lets handle answer a request in the fake's place; it returns false
// for one it leaves to the fake. nil removes it.
func (a *Amazon) Intercept(handle func(w http.ResponseWriter, r *http.Request) bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.intercept = handle
}

// Registrations returns the sign-ins the fake was asked to finish, refused
// ones included.
func (a *Amazon) Registrations() []Registration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Registration(nil), a.registrations...)
}

// Renewals returns how many sign-ins the fake renewed.
func (a *Amazon) Renewals() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.renewals
}

// SignedOut returns the access tokens the fake signed a device out with.
func (a *Amazon) SignedOut() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.signedOut...)
}

// SignIn returns a sign-in as a connect with CodeGood stores it: good for an
// hour, so a sync does not renew it.
func (a *Amazon) SignIn() amazongamessvc.SignIn {
	return a.signIn(AccessGood, time.Hour)
}

// ExpiredSignIn returns the sign-in of SignIn with an access token that has
// run out.
func (a *Amazon) ExpiredSignIn() amazongamessvc.SignIn {
	a.EndAccess("Atna|expired-access-token")
	return a.signIn("Atna|expired-access-token", -time.Hour)
}

func (a *Amazon) signIn(access string, lifetime time.Duration) amazongamessvc.SignIn {
	return amazongamessvc.SignIn{
		AccessToken:  access,
		ExpiresAt:    time.Now().UTC().Truncate(time.Millisecond).Add(lifetime),
		RefreshToken: RefreshGood,
		AccountID:    a.account.AccountID,
		UserID:       a.account.AccountID,
		Name:         a.account.GivenName + " Player",
		GivenName:    a.account.GivenName,
		DeviceName:   "Nexorious",
		DeviceSerial: "0123456789abcdef0123456789abcdef",
		DeviceType:   "A2UMVHOX7UP4V7",
	}
}

// Answer writes body as a JSON answer.
func Answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) //nolint:errcheck // a test server's answer
}

func (a *Amazon) serve(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	intercept := a.intercept
	a.mu.Unlock()
	if intercept != nil && intercept(w, r) {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch r.URL.Path {
	case PathRegister:
		a.register(w, body)
	case PathRenew:
		a.renew(w, body)
	case PathDeregister:
		a.deregister(w, r.Header.Get("Authorization"))
	case PathLibrary:
		a.library(w, r.Header.Get("x-amzn-token"), body)
	default:
		http.NotFound(w, r)
	}
}

func (a *Amazon) register(w http.ResponseWriter, body []byte) {
	var req struct {
		AuthData struct {
			Code         string `json:"authorization_code"`
			ClientID     string `json:"client_id"`
			CodeVerifier string `json:"code_verifier"`
		} `json:"auth_data"`
		RegistrationData struct {
			DeviceName   string `json:"device_name"`
			DeviceSerial string `json:"device_serial"`
			DeviceType   string `json:"device_type"`
		} `json:"registration_data"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	a.registrations = append(a.registrations, Registration{
		Code: req.AuthData.Code, ClientID: req.AuthData.ClientID, CodeVerifier: req.AuthData.CodeVerifier,
		DeviceName: req.RegistrationData.DeviceName, DeviceSerial: req.RegistrationData.DeviceSerial,
	})
	if req.AuthData.Code != CodeGood {
		Answer(w, http.StatusBadRequest, refusal("InvalidValue"))
		return
	}
	Answer(w, http.StatusOK, map[string]any{"response": map[string]any{"success": map[string]any{
		"customer_id": a.account.AccountID,
		"tokens": map[string]any{
			"bearer":  map[string]string{"access_token": AccessGood, "refresh_token": RefreshGood, "expires_in": "3600"},
			"mac_dms": map[string]string{"device_private_key": "key", "adp_token": "adp"},
		},
		"extensions": map[string]any{
			"customer_info": map[string]string{
				"user_id": a.account.AccountID, "name": a.account.GivenName + " Player", "given_name": a.account.GivenName,
			},
			"device_info": map[string]string{
				"device_name":          req.RegistrationData.DeviceName,
				"device_serial_number": req.RegistrationData.DeviceSerial,
				"device_type":          req.RegistrationData.DeviceType,
			},
		},
	}}})
}

func (a *Amazon) renew(w http.ResponseWriter, body []byte) {
	var req struct {
		SourceToken string `json:"source_token"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.SourceToken != RefreshGood {
		Answer(w, http.StatusBadRequest, map[string]string{"error": "InvalidValue", "error_description": "The provided source_token is invalid"})
		return
	}
	a.renewals++
	Answer(w, http.StatusOK, map[string]any{"access_token": AccessRenewed, "token_type": "bearer", "expires_in": 3600})
}

func (a *Amazon) deregister(w http.ResponseWriter, authorization string) {
	token := authorization[min(len("bearer "), len(authorization)):]
	if token == "" || a.ended[token] {
		Answer(w, http.StatusBadRequest, refusal("InvalidToken"))
		return
	}
	a.signedOut = append(a.signedOut, token)
	Answer(w, http.StatusOK, map[string]any{"response": map[string]any{"success": map[string]any{}}})
}

// library answers one page; the next token is the number of the next page.
func (a *Amazon) library(w http.ResponseWriter, token string, body []byte) {
	if token == "" || a.ended[token] {
		Answer(w, http.StatusUnauthorized, map[string]string{"__type": "UnauthorizedException"})
		return
	}
	var req struct {
		NextToken *string `json:"nextToken"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	page := 0
	if req.NextToken != nil {
		n, err := strconv.Atoi(*req.NextToken)
		if err != nil || n >= len(a.pages) {
			http.Error(w, "no such page", http.StatusBadRequest)
			return
		}
		page = n
	}
	entitlements := []any{}
	if page < len(a.pages) {
		for i, p := range a.pages[page] {
			entitlements = append(entitlements, map[string]any{
				"id":      "entitlement-" + strconv.Itoa(page) + "-" + strconv.Itoa(i),
				"product": map[string]string{"id": p.ID, "title": p.Title},
			})
		}
	}
	answer := map[string]any{"entitlements": entitlements}
	if page+1 < len(a.pages) {
		answer["nextToken"] = strconv.Itoa(page + 1)
	}
	Answer(w, http.StatusOK, answer)
}

func refusal(code string) map[string]any {
	return map[string]any{"response": map[string]any{"error": map[string]string{"code": code, "message": "refused"}}}
}
