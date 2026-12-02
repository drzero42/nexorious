package jobfailure

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestEnglishCatalogHasEveryCode fails when a failure code has no entry in
// the SPA's English errors catalog, so the SPA would show the English message
// in every language. A code whose text has plural forms counts when its
// _other form is there.
func TestEnglishCatalogHasEveryCode(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out, err := exec.Command(gobin, "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	root := strings.TrimSpace(string(out))
	raw, err := os.ReadFile(filepath.Join(root, "ui", "frontend", "src", "i18n", "locales", "en", "errors.json"))
	if err != nil {
		t.Fatalf("read English errors catalog: %v", err)
	}
	var catalog map[string]any
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatalf("parse English errors catalog: %v", err)
	}
	if len(Codes()) == 0 {
		t.Fatal("no failure codes declared")
	}
	for _, id := range Codes() {
		_, plain := catalog[id].(string)
		_, plural := catalog[id+"_other"].(string)
		if !plain && !plural {
			t.Errorf("failure code %q has no entry in ui/frontend/src/i18n/locales/en/errors.json", id)
		}
	}
}
