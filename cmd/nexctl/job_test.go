package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJobListTable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/jobs", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jobs": []map[string]any{{
				"id": "job-1", "job_type": "sync", "source": "steam", "status": "completed",
				"priority": "normal", "total_items": 42, "created_at": "2026-06-18T00:00:00Z",
			}},
			"total": 1, "page": 1, "per_page": 20, "total_pages": 1,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "job", "list")
	if err != nil {
		t.Fatalf("job list: %v\n%s", err, out)
	}
	if !strings.Contains(out, "job-1") || !strings.Contains(out, "steam") {
		t.Fatalf("table = %s", out)
	}
}

func TestJobListQuery(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/jobs", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("status") != "completed" {
			t.Errorf("status = %q, want completed", q.Get("status"))
		}
		if q.Get("job_type") != "sync" {
			t.Errorf("job_type = %q, want sync", q.Get("job_type"))
		}
		if q.Get("source") != "steam" {
			t.Errorf("source = %q, want steam", q.Get("source"))
		}
		if q.Get("sort_by") != "status" {
			t.Errorf("sort_by = %q, want status", q.Get("sort_by"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jobs": []map[string]any{}, "total": 0})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	_, err := runNexctl(t, srv.URL, "", "job", "list", "--status", "completed", "--type", "sync", "--source", "steam", "--sort", "status")
	if err != nil {
		t.Fatalf("job list filtered: %v", err)
	}
}

func TestJobListQuiet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/jobs", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jobs":  []map[string]any{{"id": "job-1"}, {"id": "job-2"}},
			"total": 2,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "-q", "job", "list")
	if err != nil {
		t.Fatalf("job list -q: %v", err)
	}
	if strings.TrimSpace(out) != "job-1\njob-2" {
		t.Fatalf("quiet = %q", out)
	}
}

func TestJobShowProgress(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/jobs/job-1", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "job-1", "job_type": "import", "source": "vglist", "status": "processing",
			"priority": "normal", "total_items": 10, "created_at": "2026-06-18T00:00:00Z",
			"progress": map[string]any{
				"pending": 4, "completed": 4, "pending_review": 2,
				"skipped": 0, "failed": 0, "cancelled": 3, "total": 10, "percent": 40,
			},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "job", "show", "job-1")
	if err != nil {
		t.Fatalf("job show: %v\n%s", err, out)
	}
	if !strings.Contains(out, "pending_review: 2") || !strings.Contains(out, "cancelled:      3") || !strings.Contains(out, "percent:        40") {
		t.Fatalf("progress not rendered: %s", out)
	}
}

func TestJobShowNilFields(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/jobs/job-2", func(w http.ResponseWriter, _ *http.Request) {
		// started_at / completed_at / duration_seconds / file_path / error_message all absent.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "job-2", "job_type": "sync", "source": "steam", "status": "pending",
			"priority": "normal", "total_items": 0, "created_at": "2026-06-18T00:00:00Z",
			"is_terminal": false,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "job", "show", "job-2")
	if err != nil {
		t.Fatalf("job show: %v\n%s", err, out)
	}
	if !strings.Contains(out, "started:    -") || !strings.Contains(out, "duration:   -") {
		t.Fatalf("nil fields not rendered as '-': %s", out)
	}
	if !strings.Contains(out, "terminal:   no") || !strings.Contains(out, "error:      none") {
		t.Fatalf("scalar fields not rendered: %s", out)
	}
}
