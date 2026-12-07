// Package humble implements a storefront sync adapter for Humble Bundle. It
// imports only DRM-free games downloaded directly from Humble — never ebooks,
// audio, video, or games for which only a third-party (Steam) key is granted.
//
// Humble's site is a Next.js app with no public API. The adapter reads what
// the library page itself reads (#1234): the Purchased tab's list, from the
// server action filterUserLibrary, and each purchase's detail page, as an RSC
// payload. Both answer in React's flight format: one "<id>:<json>" row per
// line, where a value Humble left out is the string "$undefined" and a string
// starting with "$" is escaped as "$$". The session is the ory_session_…
// cookie of auth.humblebundle.com.
package humble

import (
	"encoding/json"
	"strings"
)

// libraryList is the filterUserLibrary action's answer.
type libraryList struct {
	Results    *[]listItem `json:"results"`
	Success    bool        `json:"success"`
	Error      string      `json:"error"`
	Pagination struct {
		TotalDocs int `json:"totalDocs"`
	} `json:"pagination"`
}

// listItem is one item of the Purchased tab: one entitlement of one purchase.
// Its downloads are not filled in here; the purchase's detail page has them.
type listItem struct {
	ID                   string    `json:"id"`
	Title                rscString `json:"title"`
	Type                 string    `json:"type"`
	ContentID            string    `json:"contentId"`
	ProductEntitlementID string    `json:"productEntitlementId"`
}

// purchase is a detail page's userLibraryItem: one purchase and what it
// entitles to. Third-party keys (entitlements.keys) are deliberately not
// modelled, so Steam-key-only titles are never imported.
type purchase struct {
	Entitlements struct {
		Downloads rscList[entitlement] `json:"downloads"`
	} `json:"entitlements"`
}

// entitlement is one DRM-free item of a purchase. Its ID is the list item's.
type entitlement struct {
	ID        string            `json:"id"`
	Downloads rscList[download] `json:"downloads"`
}

// download is one platform's download of an entitlement.
type download struct {
	Platform       string                  `json:"platform"`
	DownloadStruct rscList[downloadStruct] `json:"downloadStruct"`
}

// downloadStruct is one file of a download. A non-empty URL.Web, the file's
// name, is what tells a real download from an empty stub.
type downloadStruct struct {
	URL struct {
		Web string `json:"web"`
	} `json:"url"`
}

// rscList is a list in a flight payload: anything that is not a JSON array
// ("$undefined", null) is an empty list.
type rscList[T any] []T

func (l *rscList[T]) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || b[0] != '[' {
		*l = nil
		return nil
	}
	var items []T
	if err := json.Unmarshal(b, &items); err != nil {
		return err
	}
	*l = items
	return nil
}

// rscString is a string in a flight payload, with its "$$" escape undone.
type rscString string

func (s *rscString) UnmarshalJSON(b []byte) error {
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if strings.HasPrefix(v, "$$") {
		v = v[1:]
	}
	*s = rscString(v)
	return nil
}
