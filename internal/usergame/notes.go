package usergame

import "github.com/drzero42/nexorious/internal/notehtml"

// cleanNote returns a personal note as it is stored: cleaned by
// internal/notehtml, so no write path can store markup the notes editor does
// not write. Nil (no note, or leave unchanged) stays nil.
func cleanNote(note *string) *string {
	if note == nil {
		return nil
	}
	s := notehtml.Sanitize(*note)
	return &s
}
