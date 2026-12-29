package seller

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// recordEnv makes the tests ask the live Sellers and store their answers:
//
//	RECORD_SELLERS=1 go test ./internal/pricetracking/seller/
//
// Prices and states change, so the literals in the tests then need a look. With
// RECORD_SELLERS=new, only what has no recorded answer yet is asked.
const recordEnv = "RECORD_SELLERS"

// exchange is one recorded request and its answer.
type exchange struct {
	URL string `json:"url"`
	// Locale is the country and language a PlayStation Store request asks for,
	// which is not in its URL.
	Locale string `json:"locale,omitempty"`
	// Asked is the body of a request that has one: every Epic Games Store
	// request goes to one URL.
	Asked  string `json:"asked,omitempty"`
	Status int    `json:"status"`
	// Location is where a redirect leads.
	Location string `json:"location,omitempty"`
	// Body is the answer, a string when it is not JSON.
	Body json.RawMessage `json:"body"`
}

// recording answers a Seller's requests from testdata, or records them.
type recording struct {
	t         *testing.T
	name      string
	recording bool
	onlyNew   bool

	mu        sync.Mutex
	exchanges map[string]exchange
	recorded  map[string]exchange
	userAgent []string
}

func (e exchange) key() string { return e.URL + " " + e.Locale + " " + e.Asked }

// replay returns the recorded answers of the Seller named name.
func replay(t *testing.T, name string) *recording {
	t.Helper()
	r := &recording{t: t, name: name, recording: os.Getenv(recordEnv) != "", onlyNew: os.Getenv(recordEnv) == "new", exchanges: map[string]exchange{}, recorded: map[string]exchange{}}
	path := "testdata/" + name + ".json"
	r.load(path)
	if r.recording {
		t.Cleanup(func() { r.save(path) })
	}
	return r
}

func (r *recording) load(path string) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && r.recording {
		return
	}
	if err != nil {
		r.t.Fatalf("read recording: %v", err)
	}
	var all []exchange
	if err := json.Unmarshal(b, &all); err != nil {
		r.t.Fatalf("read %s: %v", path, err)
	}
	for _, e := range all {
		r.exchanges[e.key()] = e
	}
}

// save adds what was recorded to the file, which another recording of the same
// test may have written to meanwhile.
func (r *recording) save(path string) {
	r.load(path)
	maps.Copy(r.exchanges, r.recorded)
	all := make([]exchange, 0, len(r.exchanges))
	for _, e := range r.exchanges {
		all = append(all, e)
	}
	slices.SortFunc(all, func(a, b exchange) int { return strings.Compare(a.key(), b.key()) })
	b, err := json.MarshalIndent(all, "", " ")
	if err != nil {
		r.t.Fatalf("encode recording: %v", err)
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o600); err != nil {
		r.t.Fatalf("write recording: %v", err)
	}
}

func (r *recording) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.userAgent = append(r.userAgent, req.Header.Get("User-Agent"))
	asked := exchange{URL: req.URL.String(), Locale: req.Header.Get(playStationLocaleHeader)}
	if req.Body != nil {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		asked.Asked = string(b)
		req.Body = io.NopCloser(bytes.NewReader(b))
	}
	key := asked.key()
	if _, has := r.exchanges[key]; r.recording && (!has || !r.onlyNew) {
		resp, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		asked.Status, asked.Location = resp.StatusCode, resp.Header.Get("Location")
		if strings.HasPrefix(r.name, "humble-bundle") {
			asked.Body = trimHumbleBundle(r.t, asked, b)
		} else if resp.StatusCode == http.StatusOK && strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
			asked.Body = trimPage(r.t, b)
		} else {
			asked.Body = trim(r.t, b, needed[r.name])
		}
		r.exchanges[key], r.recorded[key] = asked, asked
	}
	e, ok := r.exchanges[key]
	if !ok {
		r.t.Errorf("no recorded answer to %s", key)
		return &http.Response{StatusCode: http.StatusTeapot, Body: http.NoBody, Request: req}, nil
	}
	body := []byte(e.Body)
	var page string
	if json.Unmarshal(body, &page) == nil && page != "" {
		body = []byte(page)
	}
	header := http.Header{}
	if e.Location != "" {
		header.Set("Location", e.Location)
	}
	return &http.Response{StatusCode: e.Status, Header: header, Body: io.NopCloser(bytes.NewReader(body)), Request: req}, nil
}

// bulky are the parts of an answer no Seller reads, left out of a recording.
var bulky = []string{
	"_links.self", "description", "overview", "featuresDescription", "copyrights", "screenshots", "videos",
	"localizations", "supportedOperatingSystems", "bonuses", "tags", "features", "properties", "series",
	"categories", "content_descriptorids", "included_appids", "active_discounts", "editions", "genres",
	"developers", "publishers", "publisher", "pegiRating", "esrbRating", "image", "tiny_image", "additionalRequirements",
	"coverHorizontal", "coverVertical", "operatingSystems", "filters", "ratings", "userPreferredLanguage", "technologies",
	// The Microsoft Store.
	"Images", "Videos", "SearchTitles", "ProductDescription", "ShortDescription", "SkuDescription", "Attributes",
	"Packages", "RelatedProducts", "LicensingData", "ContentRatings", "Remediations", "AlternateIds", "Markets",
	"HistoricalBestAvailabilities", "FulfillmentData", "Aggregations", "BundledSkus", "EligibilityProperties",
	"PackageFeatures", "HardwareProperties", "Franchises", "ValidationData", "MerchandisingTags",
	"CMSVideos", "LegalText", "PreviewImage", "LastModifiedDate", "MaxVersion", "MinVersion", "WholesaleCurrencyCode",
	"WholesalePrice", "AvailabilityASchema", "AvailabilityBSchema", "AvailabilityId", "StartDate", "EndDate", "IsPIRequired",
	"PIFilter", "SupportedLanguages", "AdditionalLicenseTerms", "Tou", "TaxType", "GrantedEntitlementKeys", "ResourceSetIds",
	"DisplayRank", "ReleaseNotes", "Features", "Copyright", "InstallationTerms", "FirstAvailableDate", "PrivacyPolicyUri",
	"LastUpdateDate", "FulfillmentPluginId",
	"AggregateTimeSpan", "WebBlendsData", "SkuDisplayGroups", "PublisherCertificateName", "PackageFamilyName", "ApplicableLegacyPlatforms", "XboxProperties",
	"ExtendedMetadata", "PackageIdentityName", "XboxGamingMetadata", "PublisherWebsiteUri", "SortTitle", "SkuTitle", "SkuId",
	"ProductGroupId", "RevisionId", "SkuBSchema", "ProductBSchema", "XBOX", "Categories", "Treatment", "FulfillmentType",
	// The Nintendo eShop.
	"facet", "facets", "relation_words", "relation_contents", "suggest_items", "text", "hcopy", "right", "sslurl", "siurl", "iurl",
	"mvtype", "mvname", "mvurl", "mvsdates", "mvedates", "dcolors", "tag_name", "lang", "gold_point", "genre", "titlek", "maker",
	"cero", "cdp", "cont", "pmode", "player", "_highlightResult", "renderingContent", "responseHeader",
	// The PlayStation Store.
	"descriptions", "compatibilityNotices", "contentRating", "combinedLocalizedGenres", "media", "telemetryData", "action",
	"qualifications", "screenLanguages", "spokenLanguages", "personalizedMeta", "defaultProduct", "ownedTitles", "edition",
	// The Epic Games Store.
	"longDescription", "keyImages", "seller", "developer", "stack", "serviceResponse", "correlationId",
}

// needed are the parts one Seller reads that are bulky for the others.
var needed = map[string][]string{"epic-games-store": {"categories"}, "microsoft-store": {"BundledSkus"}}

// bulkyPage are the parts of a page no Seller reads: its icons, styles, forms
// and scripts, except the structured data, and what follows the game itself.
var bulkyPage = []*regexp.Regexp{
	regexp.MustCompile(`(?s)<svg.*?</svg>`),
	regexp.MustCompile(`(?s)<style.*?</style>`),
	regexp.MustCompile(`(?s)<script( type="text/javascript"| src=[^>]*)?>.*?</script>`),
	regexp.MustCompile(`(?s)<form.*?</form>`),
	regexp.MustCompile(`<(meta|input)[^>]*csrf_token[^>]*>`),
	regexp.MustCompile(`(?s)<div[^>]*class="game_(comments|devlog)[^"]*".*`),
}

// trimPage removes the bulky parts of a recorded page.
func trimPage(t *testing.T, b []byte) json.RawMessage {
	t.Helper()
	for _, part := range bulkyPage {
		b = part.ReplaceAll(b, nil)
	}
	out, err := json.Marshal(string(b))
	if err != nil {
		t.Fatalf("encode page: %v", err)
	}
	return out
}

// trim removes the bulky parts of a recorded answer. An answer that is not
// JSON is recorded as null.
func trim(t *testing.T, b []byte, keep []string) json.RawMessage {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return json.RawMessage("null")
	}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, child := range v {
				if slices.Contains(bulky, k) && !slices.Contains(keep, k) {
					delete(v, k)
					continue
				}
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(v)
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode answer: %v", err)
	}
	return out
}
