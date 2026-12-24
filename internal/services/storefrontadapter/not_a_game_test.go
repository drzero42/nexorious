package storefrontadapter_test

import (
	"testing"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

func TestNotAGameByName(t *testing.T) {
	cases := []struct {
		title string
		want  bool
	}{
		// Words anywhere in the title.
		{"The Art of Horizon Zero Dawn™", true},
		{"WipEout™ digital art book", true},
		{"Some Game Artbook", true},
		{"Detroit: Become Human™ Digital Deluxe Soundtrack", true},
		{"DIGITAL CONTENT VIEWER", true},
		{"Racer - Season Pass", true},
		{"Racer Expansion Pass", true},
		{"Racer Friend's Pass", true},
		{"Racer Friends Pass", true},
		{"Racer Add-On", true},
		{"Racer Addon Bundle", true},
		{"Racer DLC", true},
		{"Racer Demo", true},
		{"Spring Sale Goodies Collection #2", true},
		{"The Witcher Goodies Collection", true},
		{"Cyberpunk 2077 & Phantom Liberty Goodies Collection", true},
		// "The Art of" only at the start.
		{"art of rally", false},
		{"Mastering the Art of War", false},
		// Media apps only as the whole title, ignoring case, ™ and ®.
		{"YouTube", true},
		{"YouTube™", true},
		{" youtube ", true},
		{"Netflix®", true},
		{"Disney+", true},
		{"Amazon Prime Video", true},
		{"Media Player", true},
		{"Twitch Racer", false},
		{"YouTubers Life", false},
		// Words, not parts of words.
		{"Demolition Derby", false},
		{"Paddle Boat", false},
		{"Outlast 2", false},
		{"Goodiesville", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := storefrontadapter.NotAGameByName(tc.title); got != tc.want {
			t.Errorf("NotAGameByName(%q) = %v, want %v", tc.title, got, tc.want)
		}
	}
}
