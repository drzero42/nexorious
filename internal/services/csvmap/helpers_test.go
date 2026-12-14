package csvmap

import (
	"time"

	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// day formats a parsed date as "2006-01-02", or "" for none.
func day(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

// hoursOf returns the hours on a game's first Copy, where a CSV source's
// game-level hours go.
func hoursOf(g importmodel.Game) *float64 {
	if len(g.Platforms) == 0 {
		return nil
	}
	return g.Platforms[0].HoursPlayed
}

// tagNames returns a game's tag names.
func tagNames(g importmodel.Game) []string {
	var out []string
	for _, tg := range g.Tags {
		out = append(out, tg.Name)
	}
	return out
}
