package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"golang.org/x/net/html"
)

// registerHelpRoutes serves the help this install was built with at /help/:
// fsys is the static site docs.FS embeds (ADR 0016). Every state gate lets
// /help/ through (maint.IsHelpPath), so it needs no session and is there
// while the server waits on a migration, setup or the database.
func registerHelpRoutes(e *echo.Echo, fsys fs.FS) error {
	csp, err := helpContentSecurityPolicy(fsys)
	if err != nil {
		return err
	}
	serve := func(c *echo.Context) error { return serveHelp(c, fsys, csp) }
	e.GET("/help", serve)
	e.GET("/help/*", serve)
	return nil
}

// serveHelp answers a request below /help/ from fsys. A page is a directory
// with an index.html, so a path to it without its trailing slash redirects to
// the page, and a path to nothing is Starlight's 404 page.
func serveHelp(c *echo.Context, fsys fs.FS, csp string) error {
	h := c.Response().Header()
	h.Set("Content-Security-Policy", csp)

	u := c.Request().URL
	name := strings.TrimPrefix(strings.TrimPrefix(u.Path, "/help"), "/")
	if name != "" && !fs.ValidPath(strings.TrimSuffix(name, "/")) {
		return serveHelpNotFound(c, fsys)
	}
	if u.Path == "/help" || (name != "" && !strings.HasSuffix(name, "/") && isDir(fsys, name)) {
		target := u.Path + "/"
		if u.RawQuery != "" {
			target += "?" + u.RawQuery
		}
		return c.Redirect(http.StatusMovedPermanently, target)
	}
	if name == "" || strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	data, err := fs.ReadFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return serveHelpNotFound(c, fsys)
	}
	if err != nil {
		return fmt.Errorf("read help file %s: %w", name, err)
	}
	if strings.HasPrefix(name, "_astro/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(c.Response(), c.Request(), path.Base(name), time.Time{}, bytes.NewReader(data))
	return nil
}

func serveHelpNotFound(c *echo.Context, fsys fs.FS) error {
	page, err := fs.ReadFile(fsys, "404.html")
	if err != nil {
		return c.String(http.StatusNotFound, "Not Found")
	}
	c.Response().Header().Set("Cache-Control", "no-cache")
	return c.HTMLBlob(http.StatusNotFound, page)
}

func isDir(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && info.IsDir()
}

// helpContentSecurityPolicy is the server's policy (contentSecurityPolicy)
// for the help pages, which Starlight builds with inline scripts (its theme
// picker, among others): script-src allows those, each by the hash of its
// text, and no other inline script. 'wasm-unsafe-eval' lets the search
// (Pagefind) compile its WebAssembly; it runs no JavaScript from a string.
// Images may be data: URLs, which Starlight's stylesheet draws its icons with.
func helpContentSecurityPolicy(fsys fs.FS) (string, error) {
	hashes, err := inlineScriptHashes(fsys)
	if err != nil {
		return "", err
	}
	var scriptSrc strings.Builder
	scriptSrc.WriteString("script-src 'self' 'wasm-unsafe-eval'")
	for _, hash := range hashes {
		scriptSrc.WriteString(" '" + hash + "'")
	}
	return scriptSrc.String() + "; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; " +
		"object-src 'none'; " +
		"base-uri 'self'; " +
		"frame-ancestors 'none'", nil
}

// inlineScriptHashes returns the CSP source of every distinct inline script
// in the HTML pages in fsys ("sha256-<base64>"), sorted.
func inlineScriptHashes(fsys fs.FS) ([]string, error) {
	seen := map[string]bool{}
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || path.Ext(name) != ".html" {
			return nil
		}
		f, err := fsys.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		scripts, err := inlineScripts(f)
		if err != nil {
			return fmt.Errorf("parse help page %s: %w", name, err)
		}
		for _, script := range scripts {
			sum := sha256.Sum256([]byte(script))
			seen["sha256-"+base64.StdEncoding.EncodeToString(sum[:])] = true
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("hash the help pages' inline scripts: %w", err)
	}
	hashes := make([]string, 0, len(seen))
	for hash := range seen {
		hashes = append(hashes, hash)
	}
	slices.Sort(hashes)
	return hashes, nil
}

// inlineScripts returns the text of each <script> without a src in an HTML
// page, as the browser hashes it.
func inlineScripts(r io.Reader) ([]string, error) {
	var scripts []string
	z := html.NewTokenizer(r)
	inInline := false
	var text strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			if errors.Is(z.Err(), io.EOF) {
				return scripts, nil
			}
			return nil, z.Err()
		case html.StartTagToken:
			name, hasAttr := z.TagName()
			if string(name) != "script" {
				continue
			}
			inInline = true
			for hasAttr {
				var key []byte
				key, _, hasAttr = z.TagAttr()
				if string(key) == "src" {
					inInline = false
				}
			}
			text.Reset()
		case html.TextToken:
			if inInline {
				text.Write(z.Text())
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == "script" && inInline {
				scripts = append(scripts, text.String())
				inInline = false
			}
		}
	}
}
