package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckPasswordLen(t *testing.T) {
	for _, tc := range []struct {
		name     string
		password string
		want     error
	}{
		{"seven bytes is too short", "1234567", ErrPasswordTooShort},
		{"eight bytes is accepted", "12345678", nil},
		{"seventy-two bytes is accepted", strings.Repeat("a", 72), nil},
		{"seventy-three bytes is too long", strings.Repeat("a", 73), ErrPasswordTooLong},
		{"twenty-five euros are seventy-five bytes", strings.Repeat("€", 25), ErrPasswordTooLong},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckPasswordLen(tc.password)
			if !errors.Is(err, tc.want) {
				t.Fatalf("CheckPasswordLen(%d bytes) = %v, want %v", len(tc.password), err, tc.want)
			}
		})
	}
}
