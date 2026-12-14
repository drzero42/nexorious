package logging

import (
	"regexp"
	"strings"
)

// urlQueryRe matches an http(s) URL up to its query string — the same policy
// as the trace-side redaction in internal/observability/redact.go (#934).
// Go's *url.Error embeds the full request URL in its message, and outbound
// storefront APIs carry credentials in query params (Steam web_api_key, GOG
// client_secret/refresh_token), so the query must never reach a log line or a
// persisted error message.
var urlQueryRe = regexp.MustCompile(`(https?://[^?\s"']+)\?[^\s"']*`)

// ScrubURLQueries strips the query string from any http(s) URL embedded in
// free text. Text without a URL is returned unchanged (fast path).
func ScrubURLQueries(s string) string {
	if !strings.Contains(s, "://") {
		return s
	}
	return urlQueryRe.ReplaceAllString(s, "$1")
}
