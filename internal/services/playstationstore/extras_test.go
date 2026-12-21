package playstationstore

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// entitlementPages are two pages of the entitlements API, in the shape a real
// account returned (#2076): add-ons of both kinds on both platforms, one with
// PS Plus, and the entitlements that are not Owned extras.
var entitlementPages = []string{
	`{"start":0,"totalResults":5,"entitlements":[
		{"id":"EP1001-PPSA01463_00-BL3DLC1BOUNTYOFB","activeFlag":true,
		 "gameMeta":{"name":"Bounty of Blood","packageType":"PSAC","type":"PSAC"},
		 "titleMeta":{"titleId":"PPSA01463_00","name":"Borderlands 3"},
		 "rewardMeta":{"rewardServiceType":0}},
		{"id":"EP0002-CUSA06172_00-D2BEYONDLIGHT001","activeFlag":true,
		 "gameMeta":{"name":"Destiny 2: Beyond Light","packageType":"PS4AL","type":"PS4AL"},
		 "titleMeta":{"titleId":"CUSA06172_00","name":"DESTINY 2"},
		 "rewardMeta":{"rewardServiceType":2}},
		{"id":"EP4040-CUSA00001_00-THEME00000000001","activeFlag":true,
		 "gameMeta":{"name":"Dynamic Theme","packageType":"PS4MISC","packageSubType":"MISC_THEME","type":"PS4MISC"},
		 "titleMeta":{"titleId":"CUSA00001_00","name":"Some Game"},
		 "rewardMeta":{"rewardServiceType":0}},
		{"id":"EP1001-PPSA01463_00-BL3SEASONPASSCO1","activeFlag":true,
		 "gameMeta":{"name":"BL3 Season Pass","packageType":"PSCONS","type":"PSCONS"},
		 "titleMeta":{"titleId":"PPSA01463_00","name":"Borderlands 3"},
		 "rewardMeta":{"rewardServiceType":0}}
	]}`,
	`{"start":4,"totalResults":7,"entitlements":[
		{"id":"EP0001-PPSA01490_00-GAME000000000000","activeFlag":true,
		 "gameMeta":{"name":"Assassin's Creed Valhalla","packageType":"PSGD","type":"PSGD"},
		 "titleMeta":{"titleId":"PPSA01490_00","name":"Assassin's Creed Valhalla"},
		 "rewardMeta":{"rewardServiceType":0}},
		{"id":"EP0700-PPSA01234_00-EXPIREDPLUSDLC01","activeFlag":false,
		 "gameMeta":{"name":"Left PS Plus","packageType":"PSAC","type":"PSAC"},
		 "titleMeta":{"titleId":"PPSA01234_00","name":"Some PS Plus Game"},
		 "rewardMeta":{"rewardServiceType":2}},
		{"id":"EP0001-BLES00669_00-AC2DLCSEQ1200001","activeFlag":false,"entitlementType":2,
		 "gameMeta":{"name":"Sequence 12"},
		 "titleMeta":{"titleId":"BLES00669_00","name":"ASSASSIN'S CREED 2"},
		 "rewardMeta":{"rewardServiceType":0}}
	]}`,
}

func TestGetOwnedExtras(t *testing.T) {
	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/api/entitlement/v2/users/me/internal/entitlements") {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer access-token" {
			t.Errorf("Authorization = %q", got)
		}
		offsets = append(offsets, r.URL.Query().Get("offset"))
		page := entitlementPages[0]
		if r.URL.Query().Get("offset") != "0" {
			page = entitlementPages[1]
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetEntitlementPageSize(4)
	c.SetAuthFn(func(context.Context, string) (string, error) { return "access-token", nil })

	got, err := c.GetOwnedExtras(context.Background(), "npsso")
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	want := []storefrontadapter.OwnedExtra{
		{
			ExternalID: "EP1001-PPSA01463_00-BL3DLC1BOUNTYOFB", Title: "Bounty of Blood",
			Platforms: []string{"playstation-5"}, OwnershipStatus: enum.OwnershipOwned,
			ParentExternalID: "PPSA01463_00", ParentTitle: "Borderlands 3",
		},
		{
			ExternalID: "EP0002-CUSA06172_00-D2BEYONDLIGHT001", Title: "Destiny 2: Beyond Light",
			Platforms: []string{"playstation-4"}, OwnershipStatus: enum.OwnershipSubscription,
			ParentExternalID: "CUSA06172_00", ParentTitle: "DESTINY 2",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("owned extras = %+v\nwant %+v", got, want)
	}
	if want := []string{"0", "4"}; !reflect.DeepEqual(offsets, want) {
		t.Errorf("pages fetched by offset = %v, want %v", offsets, want)
	}
}

func TestGetOwnedExtras_HTTPErrorFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetAuthFn(func(context.Context, string) (string, error) { return "access-token", nil })

	// A partial list must never reach the sync: it would remove what is
	// missing from it.
	if got, err := c.GetOwnedExtras(context.Background(), "npsso"); err == nil {
		t.Fatalf("GetOwnedExtras = %v, want an error", got)
	}
}
