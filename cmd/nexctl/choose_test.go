package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

type fruit struct{ id, name string }

var fruitText = matchText[fruit]{
	none:   "no fruit named %q",
	noun:   "fruits",
	rerun:  "an id",
	listed: func(f *fruit) string { return f.id + "  " + f.name },
	picked: func(f *fruit) string { return f.name },
	prompt: "Select a fruit",
}

var fruits = []fruit{{"f1", "apple"}, {"f2", "apricot"}}

func TestPickMatch(t *testing.T) {
	cases := []struct {
		in, want, wantErr string
	}{
		{in: "\n", want: "f1"},
		{in: "", want: "f1"}, // EOF picks the default
		{in: "2\n", want: "f2"},
		{in: "3\n", wantErr: `invalid selection "3"`},
		{in: "x\n", wantErr: `invalid selection "x"`},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		got, err := pickMatch(strings.NewReader(tc.in), &out, fruits, fruitText)
		if tc.wantErr != "" {
			if err == nil || err.Error() != tc.wantErr {
				t.Errorf("in %q: err = %v, want %q", tc.in, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got.id != tc.want {
			t.Errorf("in %q: got %v, %v; want %s", tc.in, got, err, tc.want)
		}
		if want := " 1) apple\n 2) apricot\nSelect a fruit [1]: "; out.String() != want {
			t.Errorf("picker = %q, want %q", out.String(), want)
		}
	}
}

func TestChooseMatchOffTTY(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.SetIn(strings.NewReader(""))

	if _, err := chooseMatch(cmd, "kiwi", nil, fruitText); err == nil || err.Error() != `no fruit named "kiwi"` {
		t.Errorf("none: err = %v", err)
	}
	got, err := chooseMatch(cmd, "apple", fruits[:1], fruitText)
	if err != nil || got.id != "f1" {
		t.Errorf("one: got %v, %v", got, err)
	}
	_, err = chooseMatch(cmd, "ap", fruits, fruitText)
	want := "\"ap\" matches 2 fruits; re-run with an id:\n  f1  apple\n  f2  apricot"
	if err == nil || err.Error() != want {
		t.Errorf("several: err = %v, want %q", err, want)
	}
}
