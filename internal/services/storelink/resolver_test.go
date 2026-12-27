package storelink

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSteamResolver(t *testing.T) {
	got, err := NewSteamResolver().Resolve(context.Background(), "440", nil)
	if err != nil || got != "440" {
		t.Fatalf("steam resolve = (%q,%v), want (440,nil)", got, err)
	}
}

func TestGOGResolver(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/products/12345" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":12345,"slug":"the-witcher-3-wild-hunt"}`))
	}))
	defer srv.Close()
	r := NewGOGResolver(srv.Client(), srv.URL)
	got, err := r.Resolve(context.Background(), "12345", nil)
	if err != nil || got != "the-witcher-3-wild-hunt" {
		t.Fatalf("gog resolve = (%q,%v)", got, err)
	}
}

func TestEpicResolver(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ns-xyz":"fortnite","ns-abc":"other"}`))
	}))
	defer srv.Close()
	r := NewEpicResolver(srv.Client(), srv.URL)
	got, err := r.Resolve(context.Background(), "app123", map[string]string{"namespace": "ns-xyz"})
	if err != nil || got != "fortnite" {
		t.Fatalf("epic resolve = (%q,%v)", got, err)
	}
	got, err = r.Resolve(context.Background(), "app456", map[string]string{"namespace": "missing"})
	if err != nil || got != "" {
		t.Fatalf("epic resolve missing = (%q,%v), want empty", got, err)
	}
}

// fakePSNClient answers as PSN does for a title ID and counts the calls.
type fakePSNClient struct {
	signIns int
	asked   []string
}

func (f *fakePSNClient) Authenticate(context.Context, string) (string, error) {
	f.signIns++
	return "access", nil
}

func (f *fakePSNClient) ResolveConceptID(_ context.Context, _, titleID string) (string, error) {
	f.asked = append(f.asked, titleID)
	return "10000886", nil
}

// Imported DLC has an entitlement ID, which the concepts endpoint does not
// take: it gets no link, and PSN is not asked (#2202).
func TestPSNResolver_EntitlementID(t *testing.T) {
	client := &fakePSNClient{}
	r := NewPSNResolver(client, "npsso")

	for _, id := range []string{"EP9000-PPSA01521_00-BURNINGSHORESPS5", "EP0082-CUSA01615_00-IGNIS00000000001"} {
		got, err := r.Resolve(context.Background(), id, nil)
		if err != nil || got != "" {
			t.Errorf("resolve %s = (%q,%v), want no link and no error", id, got, err)
		}
	}
	if client.signIns != 0 || len(client.asked) != 0 {
		t.Errorf("signed in %d times and asked for %v, want neither", client.signIns, client.asked)
	}

	for _, id := range []string{"PPSA01521_00", "CUSA01615_00"} {
		got, err := r.Resolve(context.Background(), id, nil)
		if err != nil || got != "10000886" {
			t.Errorf("resolve %s = (%q,%v), want its concept", id, got, err)
		}
	}
}
