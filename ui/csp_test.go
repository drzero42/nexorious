package ui

import (
	"io/fs"
	"os"
	"regexp"
	"testing"
)

var (
	// scriptTag matches an opening <script> tag; group 1 holds its attributes.
	scriptTag = regexp.MustCompile(`(?is)<script\b([^>]*)>`)
	srcAttr   = regexp.MustCompile(`(?i)\ssrc\s*=`)
	// inlineHandler matches an event handler attribute such as onclick="…".
	inlineHandler = regexp.MustCompile(`(?i)<[a-z][^>]*\son[a-z]+\s*=`)
	jsURL         = regexp.MustCompile(`(?i)(href|src|action)\s*=\s*["']?\s*javascript:`)
)

// The server's Content-Security-Policy allows scripts from the server only
// (internal/api, contentSecurityPolicy), so a browser refuses an inline script,
// an inline event handler or a javascript: URL in these pages. Tests that run
// in jsdom ignore the policy and would not notice; this does.
func TestPages_NoInlineScript(t *testing.T) {
	pages := map[string][]byte{}
	for name, box := range map[string]fs.FS{
		"migrate/index.html":  MigrateBox,
		"setup/index.html":    SetupBox,
		"db-error/index.html": DBErrorBox,
	} {
		b, err := fs.ReadFile(box, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		pages[name] = b
	}
	// The SPA shell's source: Vite keeps its scripts as they are in the build.
	spa, err := os.ReadFile("frontend/index.html")
	if err != nil {
		t.Fatalf("read frontend/index.html: %v", err)
	}
	pages["frontend/index.html"] = spa

	for name, b := range pages {
		for _, m := range scriptTag.FindAllSubmatch(b, -1) {
			if !srcAttr.Match(m[1]) {
				t.Errorf("%s: inline script %q; move it to a file the page loads", name, m[0])
			}
		}
		for _, m := range inlineHandler.FindAll(b, -1) {
			t.Errorf("%s: inline event handler in %q; attach it from the page's script", name, m)
		}
		for _, m := range jsURL.FindAll(b, -1) {
			t.Errorf("%s: javascript: URL in %q", name, m)
		}
	}
}
