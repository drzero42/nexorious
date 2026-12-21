package pool

import (
	"encoding/json"
	"fmt"

	"github.com/drzero42/nexorious/internal/filter"
)

// FilterError is an invalid pool filter. Its message is shown to the API
// client as it is, unless it wraps a coded error (an achievement facet
// internal/filter refused), which the API answers with instead.
type FilterError struct {
	msg   string
	cause error
}

func (e *FilterError) Error() string { return e.msg }

// Unwrap is the coded error the filter was refused with, or nil.
func (e *FilterError) Unwrap() error { return e.cause }

// NormalizeFilter validates a raw pool filter and returns the canonical JSON
// to store, or nil for none:
//   - absent, JSON null or an empty filters array → nil (a manual pool)
//   - an unknown key → *FilterError
//   - a card with no facets → *FilterError
//   - an invalid achievement facet → *FilterError wrapping the
//     apierror internal/filter refused it with
func NormalizeFilter(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	pf, err := filter.ParsePoolFilter(raw)
	if err != nil {
		return nil, &FilterError{msg: fmt.Sprintf("invalid filter: %v", err), cause: err}
	}
	if len(pf.Filters) == 0 {
		return nil, nil
	}
	for _, card := range pf.Filters {
		if !card.HasFacets() {
			return nil, &FilterError{msg: "filter card has no facets"}
		}
		if err := card.ValidateAchievements(); err != nil {
			return nil, &FilterError{msg: err.Error(), cause: err}
		}
	}
	canonical, err := json.Marshal(pf)
	if err != nil {
		return nil, &FilterError{msg: fmt.Sprintf("invalid filter: %v", err)}
	}
	return canonical, nil
}
