package nintendoeshop_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/nintendoeshop"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// card is one virtual game card as getVgcs returns it.
type card struct {
	ApplicationID     string `json:"applicationId"`
	ApplicationName   string `json:"applicationName"`
	OwnerNaID         string `json:"ownerNaId"`
	UserNaID          string `json:"userNaId"`
	IsHidden          bool   `json:"isHidden"`
	IsLending         bool   `json:"isLending"`
	HasApplication    bool   `json:"hasReleasedApplication"`
	HasAddOnContents  bool   `json:"hasReleasedAddOnContents"`
	HasNxApplication  bool   `json:"hasReleasedNxApplication"`
	HasOunceApplicatn bool   `json:"hasReleasedOunceApplication"`
	InsertedDevice    string `json:"insertedNsDeviceId,omitempty"`
}

func owned(id, name string) card {
	return card{ApplicationID: id, ApplicationName: name, OwnerNaID: "me", UserNaID: "me", HasApplication: true, HasNxApplication: true}
}

// idToken is an unsigned JWT with the claims the client reads.
func idToken(claims string) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"none"}`)) + "." + enc([]byte(claims)) + ".sig"
}

// fakeNintendo serves the token endpoint and getVgcs. It pages cards by the
// request's offset and limit, filtered by its isHidden argument.
type fakeNintendo struct {
	cards        []card
	tokenStatus  int
	idToken      string
	graphQLError string // an errors[] entry, raw JSON
	requests     []map[string]any
	gotSession   string
	gotAPIKey    []string

	// history is the play history's entries; historyStatus, when set, is
	// its answer's status and historyBody, when set, its raw body.
	history        []historyEntry
	historyStatus  int
	historyBody    string
	noAccessToken  bool
	historyHeaders http.Header
}

// historyEntry is one play history entry as play_histories returns it.
type historyEntry struct {
	TitleID    string `json:"titleId"`
	TitleName  string `json:"titleName"`
	Platform   string `json:"platform,omitempty"`
	DeviceType string `json:"deviceType,omitempty"`
	Minutes    int    `json:"totalPlayedMinutes"`
}

func (f *fakeNintendo) serve(t *testing.T) *nintendoeshop.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/connect/1.0.0/api/token":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.gotSession = body["session_token"]
			if f.tokenStatus != 0 {
				w.WriteHeader(f.tokenStatus)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			tok := f.idToken
			if tok == "" {
				tok = idToken(`{"country":"DK"}`)
			}
			answer := map[string]any{"access_token": "at", "id_token": tok, "expires_in": 900}
			if f.noAccessToken {
				delete(answer, "access_token")
			}
			_ = json.NewEncoder(w).Encode(answer)
		case "/api/v2.0/users/me/play_histories":
			f.historyHeaders = r.Header.Clone()
			if f.historyStatus != 0 {
				w.WriteHeader(f.historyStatus)
			}
			if f.historyBody != "" {
				_, _ = w.Write([]byte(f.historyBody))
				return
			}
			entries := f.history
			if entries == nil {
				entries = []historyEntry{}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"playHistories": entries, "recentPlayHistories": []any{}, "hiddenTitleList": []any{},
				"lastUpdatedAt": "2026-12-20T10:00:00+00:00",
			})
		case "/graphql":
			f.gotAPIKey = append(f.gotAPIKey, r.Header.Get("X-Nintendo-Savanna-Client-Id"))
			var body struct {
				Variables map[string]any `json:"variables"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.requests = append(f.requests, body.Variables)
			if f.graphQLError != "" {
				_, _ = fmt.Fprintf(w, `{"errors":[%s],"data":null}`, f.graphQLError)
				return
			}
			hidden, _ := body.Variables["isHidden"].(bool)
			var set []card
			for _, c := range f.cards {
				if c.IsHidden == hidden {
					set = append(set, c)
				}
			}
			offset := int(body.Variables["offset"].(float64))
			limit := int(body.Variables["limit"].(float64))
			end := min(offset+limit, len(set))
			page := []card{}
			if offset < end {
				page = set[offset:end]
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"account": map[string]any{"vgc": map[string]any{
				"vgcViewsV2": map[string]any{"offsetInfo": map[string]any{"total": len(set), "offset": offset}, "views": page},
			}}}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return nintendoeshop.NewClientWithURLs(srv.URL, srv.URL+"/graphql", srv.URL)
}

func library(t *testing.T, c *nintendoeshop.Client) ([]storefrontadapter.ExternalGameEntry, error) {
	t.Helper()
	var got []storefrontadapter.ExternalGameEntry
	err := nintendoeshop.NewAdapter(c, "the-session-token").GetLibrary(context.Background(), 2, func(b []storefrontadapter.ExternalGameEntry) error {
		if len(b) > 2 {
			t.Errorf("batch of %d, want at most the batch size 2", len(b))
		}
		got = append(got, b...)
		return nil
	})
	sort.Slice(got, func(i, j int) bool { return got[i].ExternalID < got[j].ExternalID })
	return got, err
}

func TestGetLibrary(t *testing.T) {
	both := owned("0100000000000003", "Both Editions")
	both.HasOunceApplicatn = true
	ounce := owned("0100000000000004", "Switch 2 Only")
	ounce.HasNxApplication, ounce.HasOunceApplicatn = false, true
	addOnOnly := owned("0100000000000005", "Add-on Only")
	addOnOnly.HasApplication, addOnOnly.HasAddOnContents = false, true
	borrowed := owned("0100000000000006", "Borrowed")
	borrowed.IsLending = true
	ownedElsewhere := owned("0100000000000007", "Another Member's")
	ownedElsewhere.OwnerNaID = "someone-else"
	hidden := owned("0100000000000008", "Hidden")
	hidden.IsHidden = true
	notOnAConsole := owned("0100000000000009", "Deleted From The Console")
	onAConsole := owned("0100000000000001", "On A Console")
	onAConsole.InsertedDevice = "device-1"
	withAddOn := owned("0100000000000002", "Game And Add-on")
	withAddOn.HasAddOnContents = true

	f := &fakeNintendo{cards: []card{onAConsole, withAddOn, both, ounce, addOnOnly, borrowed, ownedElsewhere, hidden, notOnAConsole}}
	got, err := library(t, f.serve(t))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		"0100000000000001": {"nintendo-switch"},
		"0100000000000002": {"nintendo-switch"},
		"0100000000000003": {"nintendo-switch", "nintendo-switch-2"},
		"0100000000000004": {"nintendo-switch-2"},
		"0100000000000008": {"nintendo-switch"},
		"0100000000000009": {"nintendo-switch"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d games %v, want %d", len(got), got, len(want))
	}
	for _, e := range got {
		platforms, ok := want[e.ExternalID]
		if !ok {
			t.Errorf("unexpected game %s %q", e.ExternalID, e.Title)
			continue
		}
		if !slices.Equal(e.Platforms, platforms) {
			t.Errorf("%s platforms = %v, want %v", e.ExternalID, e.Platforms, platforms)
		}
		if e.OwnershipStatus != enum.OwnershipOwned || e.Title == "" {
			t.Errorf("%s = %+v, want an owned game with its title", e.ExternalID, e)
		}
	}

	if f.gotSession != "the-session-token" {
		t.Errorf("token endpoint got session token %q", f.gotSession)
	}
	for _, key := range f.gotAPIKey {
		if key == "" {
			t.Error("a card-list request went without the API key")
		}
	}
	// Both the visible and the hidden cards are read, with the ID token and
	// its country.
	var sawHidden, sawVisible bool
	for _, v := range f.requests {
		if v["idToken"] != idToken(`{"country":"DK"}`) || v["country"] != "DK" {
			t.Errorf("request variables idToken/country = %v/%v", v["idToken"], v["country"])
		}
		switch v["isHidden"] {
		case true:
			sawHidden = true
		case false:
			sawVisible = true
		}
	}
	if !sawHidden || !sawVisible {
		t.Errorf("read visible %v, hidden %v; want both", sawVisible, sawHidden)
	}
}

// hoursOn is the hours a game's entry gives its Copy on platform.
func hoursOn(e storefrontadapter.ExternalGameEntry, platform string) float64 {
	if e.PlatformPlaytimeHours == nil {
		if len(e.Platforms) > 0 && e.Platforms[0] == platform {
			return e.PlaytimeHours
		}
		return 0
	}
	return e.PlatformPlaytimeHours[platform]
}

func TestGetLibraryPlayHistory(t *testing.T) {
	switchOnly := owned("0100000000000001", "Switch Only")
	ounce := owned("0400000000000002", "Switch 2 Only")
	ounce.HasNxApplication, ounce.HasOunceApplicatn = false, true
	both := owned("0100000000000003", "Both Editions")
	both.HasOunceApplicatn = true
	bothByName := owned("0100000000000004", "Both Editions By Name")
	bothByName.HasOunceApplicatn = true
	unplayed := owned("0100000000000005", "Never Played")

	f := &fakeNintendo{
		cards: []card{switchOnly, ounce, both, bothByName, unplayed},
		history: []historyEntry{
			// A Switch game played on both consoles is still the Switch Copy.
			{TitleID: "0100000000000001", Platform: "HAC", Minutes: 90},
			{TitleID: "0100000000000001", Platform: "BEE", Minutes: 30},
			{TitleID: "0400000000000002", Platform: "BEE", Minutes: 45},
			// Owned for both: split by console, entries for one console added up.
			{TitleID: "0100000000000003", Platform: "HAC", Minutes: 30},
			{TitleID: "0100000000000003", Platform: "HAC", Minutes: 30},
			{TitleID: "0100000000000003", Platform: "BEE", Minutes: 150},
			// Display names, and the older deviceType field.
			{TitleID: "0100000000000004", Platform: "Nintendo Switch", Minutes: 6},
			{TitleID: "0100000000000004", DeviceType: "Nintendo Switch 2", Minutes: 12},
			// Played, not owned: a cartridge or a borrowed game.
			{TitleID: "0100000000000099", TitleName: "Cartridge", Platform: "HAC", Minutes: 600},
		},
	}
	got, err := library(t, f.serve(t))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]map[string]float64{
		"0100000000000001": {"nintendo-switch": 2},
		"0400000000000002": {"nintendo-switch-2": 0.75},
		"0100000000000003": {"nintendo-switch": 1, "nintendo-switch-2": 2.5},
		"0100000000000004": {"nintendo-switch": 0.1, "nintendo-switch-2": 0.2},
		"0100000000000005": {"nintendo-switch": 0},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d games %v, want %d: a played game with no owned card adds no game", len(got), got, len(want))
	}
	for _, e := range got {
		w, ok := want[e.ExternalID]
		if !ok {
			t.Errorf("unexpected game %s %q", e.ExternalID, e.Title)
			continue
		}
		for _, p := range e.Platforms {
			if h := hoursOn(e, p); h != w[p] {
				t.Errorf("%s hours on %s = %v, want %v", e.ExternalID, p, h, w[p])
			}
		}
	}

	if got := f.historyHeaders.Get("Authorization"); got != "Bearer at" {
		t.Errorf("play history Authorization = %q, want the access token", got)
	}
	if f.historyHeaders.Get("Gentry-Locale") == "" || f.historyHeaders.Get("User-Agent") == "" {
		t.Errorf("play history went without gentry-locale or User-Agent: %v", f.historyHeaders)
	}
}

func TestGetLibraryPlayHistoryFailures(t *testing.T) {
	bothCard := owned("0100000000000001", "Both Editions")
	bothCard.HasOunceApplicatn = true
	for _, tc := range []struct {
		name        string
		f           fakeNintendo
		siteChanged bool
	}{
		{name: "play history down", f: fakeNintendo{historyStatus: http.StatusInternalServerError, historyBody: `{}`}},
		{name: "play history refuses the token", f: fakeNintendo{historyStatus: http.StatusUnauthorized, historyBody: `{}`}},
		{name: "no access token", f: fakeNintendo{noAccessToken: true}},
		{name: "no play history list", f: fakeNintendo{historyBody: `{"items":[]}`}, siteChanged: true},
		{name: "not JSON", f: fakeNintendo{historyBody: `<html>maintenance</html>`}, siteChanged: true},
		{name: "unknown console on a game owned for both", f: fakeNintendo{history: []historyEntry{
			{TitleID: "0100000000000001", Platform: "Nintendo Switch 3", Minutes: 10},
		}}, siteChanged: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.f
			f.cards = []card{bothCard}
			_, err := library(t, f.serve(t))
			if err == nil {
				t.Fatal("the sync did not fail")
			}
			if errors.Is(err, storefrontadapter.ErrCredentials) {
				t.Errorf("err = %v, want no credentials error: the session token just worked", err)
			}
			if got := errors.Is(err, storefrontadapter.ErrSiteChanged); got != tc.siteChanged {
				t.Errorf("err = %v, site changed %v, want %v", err, got, tc.siteChanged)
			}
		})
	}

	t.Run("unknown console on a game owned for one console is fine", func(t *testing.T) {
		f := &fakeNintendo{
			cards:   []card{owned("0100000000000001", "Switch Only")},
			history: []historyEntry{{TitleID: "0100000000000001", Platform: "Nintendo Switch 3", Minutes: 60}},
		}
		got, err := library(t, f.serve(t))
		if err != nil {
			t.Fatal(err)
		}
		if h := hoursOn(got[0], "nintendo-switch"); h != 1 {
			t.Errorf("hours = %v, want 1", h)
		}
	})
}

func TestGetLibraryPages(t *testing.T) {
	nintendoeshop.SetPageSizeForTest(t, 2)
	f := &fakeNintendo{}
	for i := range 5 {
		f.cards = append(f.cards, owned(fmt.Sprintf("01000000000000%02d", i), fmt.Sprintf("Game %d", i)))
	}
	got, err := library(t, f.serve(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Errorf("got %d games over pages of 2, want 5", len(got))
	}
}

func TestGetLibraryFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		f    fakeNintendo
		want error
	}{
		{name: "session token refused", f: fakeNintendo{tokenStatus: http.StatusBadRequest}, want: storefrontadapter.ErrCredentials},
		{name: "session token unauthorized", f: fakeNintendo{tokenStatus: http.StatusUnauthorized}, want: storefrontadapter.ErrCredentials},
		{name: "API key no longer accepted", f: fakeNintendo{graphQLError: `{"message":"No API key found","extensions":{"code":"UNAUTHORIZED","errorCode":5202}}`}, want: nintendoeshop.ErrAPIKeyChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.f
			f.cards = []card{owned("0100000000000001", "A Game")}
			if _, err := library(t, f.serve(t)); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}

	t.Run("the changed API key is a changed site", func(t *testing.T) {
		if !errors.Is(nintendoeshop.ErrAPIKeyChanged, storefrontadapter.ErrSiteChanged) {
			t.Error("ErrAPIKeyChanged does not wrap storefrontadapter.ErrSiteChanged")
		}
	})

	for _, tc := range []struct {
		name string
		f    fakeNintendo
	}{
		{name: "token endpoint down", f: fakeNintendo{tokenStatus: http.StatusServiceUnavailable}},
		{name: "ID token without a country", f: fakeNintendo{idToken: idToken(`{"sub":"x"}`)}},
		{name: "another GraphQL error", f: fakeNintendo{graphQLError: `{"message":"JWT_VERIFY_FAILED","extensions":{"errorCode":9711}}`}},
	} {
		t.Run(tc.name+" fails the sync without a credentials error", func(t *testing.T) {
			f := tc.f
			f.cards = []card{owned("0100000000000001", "A Game")}
			_, err := library(t, f.serve(t))
			if err == nil || errors.Is(err, storefrontadapter.ErrCredentials) || errors.Is(err, nintendoeshop.ErrAPIKeyChanged) {
				t.Fatalf("err = %v, want a plain failure", err)
			}
		})
	}
}
