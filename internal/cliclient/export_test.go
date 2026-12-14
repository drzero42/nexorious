package cliclient

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTriggerExport(t *testing.T) {
	for _, format := range []string{"json", "csv"} {
		format := format
		t.Run(format, func(t *testing.T) {
			var gotMethod, gotPath string
			mux := http.NewServeMux()
			mux.HandleFunc("/api/export/"+format, func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotPath = r.URL.Path
				_ = json.NewEncoder(w).Encode(map[string]any{
					"job_id":          "exp-1",
					"status":          "pending",
					"message":         "export enqueued",
					"estimated_items": 42,
				})
			})
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)
			c := New(srv.URL)

			result, err := c.TriggerExport(t.Context(), "k", format)
			if err != nil {
				t.Fatalf("TriggerExport(%q): %v", format, err)
			}
			if result.JobID != "exp-1" {
				t.Errorf("job_id = %q, want exp-1", result.JobID)
			}
			if result.Status != "pending" {
				t.Errorf("status = %q, want pending", result.Status)
			}
			if result.EstimatedItems != 42 {
				t.Errorf("estimated_items = %d, want 42", result.EstimatedItems)
			}
			if gotMethod != http.MethodPost {
				t.Errorf("method = %q, want POST", gotMethod)
			}
			if gotPath != "/api/export/"+format {
				t.Errorf("path = %q, want /api/export/%s", gotPath, format)
			}
		})
	}
}

func TestTriggerExportUnsupportedFormat(t *testing.T) {
	c := New("http://localhost")
	_, err := c.TriggerExport(t.Context(), "k", "xml")
	if err == nil {
		t.Fatal("expected error for unsupported format, got nil")
	}
	want := `unsupported export format "xml"`
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}
