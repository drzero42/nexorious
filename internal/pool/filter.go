package pool

import (
	"encoding/json"
	"fmt"

	"github.com/drzero42/nexorious/internal/filter"
)

// FilterError is an invalid pool filter. Its message is shown to the API
// client as it is.
type FilterError struct{ msg string }

func (e *FilterError) Error() string { return e.msg }

// NormalizeFilter validates a raw pool filter and returns the canonical JSON
// to store, or nil for none:
//   - absent, JSON null or an empty filters array → nil (a manual pool)
//   - an unknown key → *FilterError
//   - a card with no facets → *FilterError
func NormalizeFilter(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	pf, err := filter.ParsePoolFilter(raw)
	if err != nil {
		return nil, &FilterError{msg: fmt.Sprintf("invalid filter: %v", err)}
	}
	if len(pf.Filters) == 0 {
		return nil, nil
	}
	for _, card := range pf.Filters {
		if !card.HasFacets() {
			return nil, &FilterError{msg: "filter card has no facets"}
		}
	}
	canonical, err := json.Marshal(pf)
	if err != nil {
		return nil, &FilterError{msg: fmt.Sprintf("invalid filter: %v", err)}
	}
	return canonical, nil
}
