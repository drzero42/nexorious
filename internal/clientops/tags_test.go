package clientops

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/drzero42/nexorious/internal/cliclient"
)

func TestResolveTagRef(t *testing.T) {
	const favID = "dddddddd-dddd-dddd-dddd-dddddddddddd"
	var lists atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tags", func(w http.ResponseWriter, _ *http.Request) {
		lists.Add(1)
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee", "name": "Backlog"},
			{"id": favID, "name": "Favourites"},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := cliclient.New(srv.URL)

	tests := []struct {
		ref, wantID, wantErr string
	}{
		{ref: favID, wantID: favID},
		{ref: "FAVOURITES", wantID: favID},
		{ref: "ffffffff-ffff-ffff-ffff-ffffffffffff", wantErr: "no tag with id ffffffff-ffff-ffff-ffff-ffffffffffff"},
		{ref: "Nope", wantErr: `no tag named "Nope"`},
	}
	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			lists.Store(0)
			tag, err := ResolveTagRef(t.Context(), c, "k", tt.ref)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil || tag.ID != tt.wantID {
				t.Fatalf("tag = %+v, err = %v; want id %s", tag, err, tt.wantID)
			}
			if n := lists.Load(); n != 1 {
				t.Errorf("listed tags %d times, want once", n)
			}
		})
	}
}
