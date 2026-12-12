// Package notehtml is the one definition of what a game's personal notes may
// contain: the HTML the notes editor writes, kept by an allow-list that matches
// the SPA's display-time sanitizer (ui/frontend/src/lib/sanitize-notes.ts).
// Sanitize cleans a note before internal/usergame stores it; FromText and
// Heading turn plain text (from an import source whose notes are text) into
// that HTML.
//
// The two allow-lists stay in step through testdata/editor.html, the editor's
// own HTML: both sanitizers' tests check that it comes out unchanged.
package notehtml

import (
	"regexp"
	"slices"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	nethtml "golang.org/x/net/html"
)

// The editor's own link attributes. A link that opens a new tab always gets
// this rel, so a note cannot drop noopener and hand the new page our window.
const (
	linkTarget = "_blank"
	linkRel    = "noopener noreferrer nofollow"
)

var policy = newPolicy()

func newPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	// The elements the notes editor (TipTap StarterKit) produces, plus b, i and
	// h4-h6, which notes from the API and the imports may carry.
	p.AllowElements(
		"p", "br", "strong", "b", "em", "i", "s", "u", "code", "pre", "blockquote",
		"h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "li", "hr",
	)
	// A link whose target is dropped stays a link element, as in the SPA.
	p.AllowNoAttrs().OnElements("a")
	// The link targets DOMPurify allows, which the SPA uses: never javascript:,
	// data: or vbscript:.
	p.AllowURLSchemes("http", "https", "ftp", "ftps", "mailto", "tel", "callto", "sms", "cid", "xmpp", "matrix")
	p.AllowRelativeURLs(true)
	p.RequireParseableURLs(true)
	p.AllowAttrs("href").OnElements("a")
	// target and rel are kept only to open links in a new tab: fixLinks
	// rewrites both.
	p.AllowAttrs("target", "rel").OnElements("a")
	// start and type number an ordered list.
	p.AllowAttrs("start").Matching(regexp.MustCompile(`^-?[0-9]+$`)).OnElements("ol")
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^[1aAiI]$`)).OnElements("ol")
	return p
}

// Sanitize returns a note as HTML holding only the editor's formatting: no
// script, event handler, style or unsafe link target survives, and a link that
// opens a new tab gets the editor's target and rel. Text outside markup is
// escaped, so plain text comes back as the same text. The HTML is written the
// way the browser writes the editor's, so a note from the editor comes back
// unchanged.
func Sanitize(note string) string {
	return serialize(policy.Sanitize(note))
}

// serialize writes the policy's output again the way a browser serializes the
// DOM (and so the SPA's sanitizer and the editor): text escapes only &, <, >
// and the non-breaking space, an attribute value only &, ", <, > and the
// non-breaking space; quotes in text stay as they are. On the way it rewrites
// each link the way the SPA's sanitizer does: one with a target opens a new
// tab with the editor's rel, one without keeps no rel.
func serialize(s string) string {
	z := nethtml.NewTokenizer(strings.NewReader(s))
	var b strings.Builder
	for {
		if z.Next() == nethtml.ErrorToken {
			return b.String()
		}
		tok := z.Token()
		switch tok.Type {
		case nethtml.TextToken:
			b.WriteString(textEscaper.Replace(tok.Data))
		case nethtml.StartTagToken, nethtml.SelfClosingTagToken:
			if tok.Data == "a" {
				tok.Attr = linkAttrs(tok.Attr)
			}
			b.WriteString("<" + tok.Data)
			for _, a := range tok.Attr {
				b.WriteString(" " + a.Key + `="` + attrEscaper.Replace(a.Val) + `"`)
			}
			b.WriteString(">")
		case nethtml.EndTagToken:
			b.WriteString("</" + tok.Data + ">")
		default:
			// The policy leaves no comment or doctype; anything else is dropped.
		}
	}
}

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\u00a0", "&nbsp;")
	attrEscaper = strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;", "\u00a0", "&nbsp;")
)

// EscapeText returns text escaped as it is in a note's HTML: &, <, > and the
// non-breaking space; quotes stay as they are. A search matches a note's text
// with it.
func EscapeText(text string) string {
	return textEscaper.Replace(text)
}

// linkAttrs returns a link's attributes with target and rel set as serialize
// describes, each in the place it had (a new rel goes last, as in the DOM).
func linkAttrs(in []nethtml.Attribute) []nethtml.Attribute {
	hasTarget := slices.ContainsFunc(in, func(a nethtml.Attribute) bool { return a.Key == "target" })
	attrs := make([]nethtml.Attribute, 0, len(in)+1)
	hasRel := false
	for _, a := range in {
		switch a.Key {
		case "target":
			a.Val = linkTarget
		case "rel":
			if !hasTarget {
				continue
			}
			a.Val = linkRel
			hasRel = true
		}
		attrs = append(attrs, a)
	}
	if hasTarget && !hasRel {
		attrs = append(attrs, nethtml.Attribute{Key: "rel", Val: linkRel})
	}
	return attrs
}

// Heading returns a plain-text heading as a bold paragraph of note HTML, for a
// source whose note has a title (Grouvee's review title). A blank heading
// returns an empty string.
func Heading(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return "<p><strong>" + textEscaper.Replace(text) + "</strong></p>"
}

// FromText returns a plain-text note as note HTML: the text is escaped, a run
// of lines separated by blank lines becomes a paragraph, and a single line
// break becomes a br. Text that is only whitespace returns an empty string.
func FromText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var b strings.Builder
	var para []string
	flush := func() {
		if len(para) == 0 {
			return
		}
		b.WriteString("<p>")
		for i, line := range para {
			if i > 0 {
				b.WriteString("<br>")
			}
			b.WriteString(textEscaper.Replace(line))
		}
		b.WriteString("</p>")
		para = para[:0]
	}
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		para = append(para, line)
	}
	flush()
	return b.String()
}
