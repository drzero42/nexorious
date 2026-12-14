package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckUsername(t *testing.T) {
	for _, tc := range []struct {
		name     string
		raw      string
		wantName string
		wantErr  error
	}{
		{"empty is required", "", "", ErrUsernameRequired},
		{"spaces only is required", "   ", "", ErrUsernameRequired},
		{"two bytes is too short", "ab", "ab", ErrUsernameLength},
		{"three bytes is accepted", "abc", "abc", nil},
		{"one hundred bytes is accepted", strings.Repeat("a", 100), strings.Repeat("a", 100), nil},
		{"one hundred and one bytes is too long", strings.Repeat("a", 101), strings.Repeat("a", 101), ErrUsernameLength},
		{"one euro is three bytes", "€", "€", nil},
		{"thirty-four euros are a hundred and two bytes", strings.Repeat("€", 34), strings.Repeat("€", 34), ErrUsernameLength},
		{"surrounding spaces are trimmed", "  alice\t", "alice", nil},
		{"surrounding spaces do not count towards the length", "  " + strings.Repeat("a", 100) + "  ", strings.Repeat("a", 100), nil},
		{"two bytes with spaces is too short", " ab ", "ab", ErrUsernameLength},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CheckUsername(tc.raw)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("CheckUsername(%q) error = %v, want %v", tc.raw, err, tc.wantErr)
			}
			if got != tc.wantName {
				t.Fatalf("CheckUsername(%q) = %q, want %q", tc.raw, got, tc.wantName)
			}
		})
	}
}
