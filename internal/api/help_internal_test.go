package api

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"
)

const (
	helpThemeScript  = "document.documentElement.dataset.theme = 'dark';"
	helpModuleScript = "import './x.js';"
)

// helpSite stands in for the built help: two pages with inline scripts, an
// asset, and Starlight's 404 page.
func helpSite() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte(`<html><head><script>` + helpThemeScript + `</script></head><body>help index</body></html>`)},
		"user-guide/index.html": {Data: []byte(`<html><head><script>` + helpThemeScript + `</script>` +
			`<script type="module" src="/help/_astro/page.js"></script></head>` +
			`<body>user guide<script type="module">` + helpModuleScript + `</script></body></html>`)},
		"_astro/page.js": {Data: []byte("console.log(1)")},
		"404.html":       {Data: []byte(`<html><body>page not found</body></html>`)},
	}
}

func newHelpEcho(t *testing.T) *echo.Echo {
	t.Helper()
	e := echo.New()
	if err := registerHelpRoutes(e, helpSite()); err != nil {
		t.Fatalf("registerHelpRoutes: %v", err)
	}
	return e
}

func getHelp(e *echo.Echo, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func scriptHash(script string) string {
	sum := sha256.Sum256([]byte(script))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func TestHelp_ServesAPage(t *testing.T) {
	rec := getHelp(newHelpEcho(t), "/help/user-guide/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "user guide") {
		t.Errorf("body = %q, want the user guide page", rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
}

func TestHelp_IndexAtTheRoot(t *testing.T) {
	rec := getHelp(newHelpEcho(t), "/help/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "help index") {
		t.Fatalf("status = %d, body = %q; want the help index", rec.Code, rec.Body)
	}
}

// The pages' inline scripts (Starlight's theme picker and the like) run under
// a policy that allows exactly those scripts, by hash, and no other inline
// script.
func TestHelp_PolicyAllowsThePagesInlineScriptsByHash(t *testing.T) {
	csp := getHelp(newHelpEcho(t), "/help/user-guide/").Header().Get("Content-Security-Policy")
	var scriptSrc string
	for directive := range strings.SplitSeq(csp, ";") {
		if d := strings.TrimSpace(directive); strings.HasPrefix(d, "script-src ") {
			scriptSrc = d
		}
	}
	for _, want := range []string{"'self'", scriptHash(helpThemeScript), scriptHash(helpModuleScript), "'wasm-unsafe-eval'"} {
		if !strings.Contains(scriptSrc, want) {
			t.Errorf("script-src = %q, want it to contain %s", scriptSrc, want)
		}
	}
	if strings.Contains(scriptSrc, "'unsafe-inline'") {
		t.Errorf("script-src = %q allows every inline script", scriptSrc)
	}
	if strings.Count(scriptSrc, "'sha256-") != 2 {
		t.Errorf("script-src = %q, want one hash per distinct inline script", scriptSrc)
	}
	if !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("CSP = %q, want framing forbidden as everywhere else", csp)
	}
}

// Every page is a directory with an index.html, so a link written without its
// trailing slash still reaches the page.
func TestHelp_PathWithoutTrailingSlashRedirects(t *testing.T) {
	e := newHelpEcho(t)
	for path, want := range map[string]string{
		"/help":                "/help/",
		"/help/user-guide":     "/help/user-guide/",
		"/help/user-guide?x=1": "/help/user-guide/?x=1",
	} {
		rec := getHelp(e, path)
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != want {
			t.Errorf("GET %s: status = %d, Location = %q; want 301 to %s", path, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}

func TestHelp_UnknownPathIsTheNotFoundPage(t *testing.T) {
	e := newHelpEcho(t)
	for _, path := range []string{"/help/no-such-guide/", "/help/no-such-file.js", "/help/../ui.go", "/help/%2e%2e/ui.go"} {
		rec := getHelp(e, path)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404", path, rec.Code)
		}
	}
	rec := getHelp(e, "/help/no-such-guide/")
	if !strings.Contains(rec.Body.String(), "page not found") {
		t.Errorf("body = %q, want the help's 404 page", rec.Body)
	}
}

// Astro names its assets by content hash; a page is the same URL in the next
// version, so it is revalidated.
func TestHelp_CachesHashedAssetsOnly(t *testing.T) {
	e := newHelpEcho(t)
	if cc := getHelp(e, "/help/_astro/page.js").Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("asset Cache-Control = %q, want immutable", cc)
	}
	if cc := getHelp(e, "/help/user-guide/").Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("page Cache-Control = %q, want no-cache", cc)
	}
}
