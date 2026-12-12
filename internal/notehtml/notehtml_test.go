package notehtml

import (
	"os"
	"strings"
	"testing"
)

// The notes editor's HTML, shared with the SPA's sanitizer test
// (ui/frontend/src/lib/sanitize-notes.test.ts), which checks that the editor
// still writes exactly this. Both sanitizers must return it unchanged.
func editorFixture(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/editor.html")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return strings.TrimSpace(string(b))
}

func TestSanitizeKeepsTheEditorHTML(t *testing.T) {
	html := editorFixture(t)
	if got := Sanitize(html); got != html {
		t.Errorf("Sanitize changed the editor's HTML\n got: %s\nwant: %s", got, html)
	}
}

func TestSanitizeGivesANewTabLinkTheEditorRel(t *testing.T) {
	want := `<a href="https://example.com" target="_blank" rel="noopener noreferrer nofollow">l</a>`
	for _, in := range []string{
		`<a href="https://example.com" target="_top" rel="opener">l</a>`,
		`<a href="https://example.com" target="_top">l</a>`,
		`<a href="https://example.com" target="_top" rel="noopener">l</a>`,
	} {
		if got := Sanitize(in); got != want {
			t.Errorf("Sanitize(%s)\n got: %s\nwant: %s", in, got, want)
		}
	}
}

func TestSanitizeDropsRelFromALinkWithoutTarget(t *testing.T) {
	in := `<a href="https://example.com" rel="opener">l</a>`
	want := `<a href="https://example.com">l</a>`
	if got := Sanitize(in); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestSanitizeKeepsPlainTextEscaped(t *testing.T) {
	if got, want := Sanitize("Finished 2 < 3 & more"), "Finished 2 &lt; 3 &amp; more"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSanitizeRemoves(t *testing.T) {
	for name, html := range map[string]string{
		"an event handler":              `<img src=x onerror=alert(1)>`,
		"a script element":              `<script>alert(1)</script>`,
		"an svg with an onload handler": `<svg onload=alert(1)></svg>`,
		"an iframe":                     `<iframe src="https://example.com"></iframe>`,
		"a form":                        `<form action="https://example.com"><input name="password"></form>`,
		"a style element":               `<style>body{display:none}</style>`,
		"a meta refresh":                `<meta http-equiv="refresh" content="0;url=https://example.com">`,
	} {
		t.Run(name, func(t *testing.T) {
			if got := Sanitize("<p>ok</p>" + html); got != "<p>ok</p>" {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestSanitizeDropsAnUnsafeLinkTargetButKeepsTheText(t *testing.T) {
	for name, href := range map[string]string{
		"javascript:": "javascript:alert(1)",
		"javascript: with mixed case and whitespace": " JaVaScRiPt:alert(1)",
		"data:":    "data:text/html,alert(1)",
		"vbscript": "vbscript:msgbox(1)",
	} {
		t.Run(name, func(t *testing.T) {
			got := Sanitize(`<a href="` + href + `" target="_blank">click</a>`)
			if strings.Contains(got, "href") || !strings.Contains(got, "click") {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestSanitizeDropsAttributesOutsideTheAllowList(t *testing.T) {
	in := `<p style="position:fixed" class="x" id="y" data-x="1" aria-label="a" title="t">text</p>` +
		`<a href="https://example.com" rel="opener" onclick="alert(1)">l</a>`
	want := `<p>text</p><a href="https://example.com">l</a>`
	if got := Sanitize(in); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestSanitizeIsIdempotent(t *testing.T) {
	in := `<p>it's "x" <a href="https://e.com/?a=1&b=2" target="x">l</a></p><b>b</b><h5>h</h5>`
	once := Sanitize(in)
	if twice := Sanitize(once); twice != once {
		t.Errorf("not idempotent\n once: %s\ntwice: %s", once, twice)
	}
}

func TestFromText(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"markup characters are escaped": {"Tom & Jerry <3", "<p>Tom &amp; Jerry &lt;3</p>"},
		"a single line break is kept":   {"Tom & Jerry <3\nsecond line", "<p>Tom &amp; Jerry &lt;3<br>second line</p>"},
		"a blank line starts a paragraph": {
			"one\r\n\r\n\n two\nthree", "<p>one</p><p> two<br>three</p>",
		},
		"surrounding blank lines are dropped": {"\n\nx\n\n", "<p>x</p>"},
		"only whitespace is empty":            {" \n \n", ""},
		"empty is empty":                      {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := FromText(tc.in); got != tc.want {
				t.Errorf("FromText(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestFromTextSurvivesSanitize(t *testing.T) {
	html := FromText("a < b & \"c\" 'd'\n\nnext")
	if got := Sanitize(html); got != html {
		t.Errorf("Sanitize changed FromText's output\n got: %s\nwant: %s", got, html)
	}
}

func TestSanitizeKeepsALinkWithoutAttributes(t *testing.T) {
	// As DOMPurify does: the link text stays a link element, only its unsafe
	// target goes.
	if got, want := Sanitize(`<a href="javascript:alert(1)">click</a>`), "<a>click</a>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHeading(t *testing.T) {
	if got, want := Heading("A & <B>"), "<p><strong>A &amp; &lt;B&gt;</strong></p>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := Heading(" \n"); got != "" {
		t.Errorf("blank heading = %q, want empty", got)
	}
}
