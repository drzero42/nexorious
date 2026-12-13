package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// The shared test container connects as its POSTGRES_USER, a superuser — the
// exact setup #1357 warns about.
func TestAdminHealthWarnings_ReportsPrivilegedDBRole(t *testing.T) {
	useMatchingClient(t)
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, adminTok := loginNewUser(t, e, "health-admin", true)

	rec := sessionRequest(t, e, http.MethodGet, "/api/admin/health-warnings", adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Warnings []struct {
			Code string `json:"code"`
			Role string `json:"role"`
		} `json:"warnings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Warnings) != 1 || resp.Warnings[0].Code != "db_role_privileged" || resp.Warnings[0].Role != "test" {
		t.Fatalf("warnings = %+v, want one db_role_privileged for role test", resp.Warnings)
	}
}

// Security posture is admin-only information.
func TestAdminHealthWarnings_NonAdminForbidden(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, regTok := loginNewUser(t, e, "health-regular", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/admin/health-warnings", regTok)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for non-admin, got %d: %s", rec.Code, rec.Body.String())
	}
}

// Without a usable client for the server, admins are warned before the first
// backup fails, with the server's version and the clients found.
func TestAdminHealthWarnings_ReportsMissingClient(t *testing.T) {
	useNoMatchingClient(t)
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, adminTok := loginNewUser(t, e, "health-admin-client", true)

	rec := sessionRequest(t, e, http.MethodGet, "/api/admin/health-warnings", adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Warnings []struct {
			Code          string `json:"code"`
			ServerVersion string `json:"server_version"`
			Needed        string `json:"needed"`
			Found         string `json:"found"`
		} `json:"warnings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	server := testServerVersion(t)
	for _, w := range resp.Warnings {
		if w.Code != "pg_client_unavailable" {
			continue
		}
		if w.ServerVersion != server.String() || w.Needed != fmt.Sprint(server.Major()) || !strings.Contains(w.Found, "/opt/pg") {
			t.Errorf("pg_client_unavailable = %+v, want server %s, needed %d and the client found", w, server, server.Major())
		}
		return
	}
	t.Fatalf("warnings = %+v, want pg_client_unavailable", resp.Warnings)
}
