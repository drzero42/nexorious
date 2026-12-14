package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// matchText is how one noun's matches for a ref read: the error when nothing
// matches, the off-TTY list asking for a re-run, and the picker.
type matchText[T any] struct {
	none   string          // the error when nothing matches; %q is the ref
	noun   string          // the matches, plural: "games"
	rerun  string          // what to re-run with: "an id"
	listed func(*T) string // a match in the off-TTY list
	picked func(*T) string // a match in the picker
	prompt string          // the picker's prompt, before " [1]: "
}

// chooseMatch returns a ref's one match. Several matches prompt a picker on a
// TTY; off a TTY the error lists them and asks for a re-run.
func chooseMatch[T any](cmd *cobra.Command, ref string, matches []T, txt matchText[T]) (*T, error) {
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf(txt.none, ref)
	case 1:
		return &matches[0], nil
	}
	if interactive(cmd) {
		return pickMatch(cmd.InOrStdin(), cmd.OutOrStdout(), matches, txt)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%q matches %d %s; re-run with %s:", ref, len(matches), txt.noun, txt.rerun)
	for i := range matches {
		fmt.Fprintf(&b, "\n  %s", txt.listed(&matches[i]))
	}
	return nil, fmt.Errorf("%s", b.String())
}

// pickMatch numbers the matches and reads the user's choice; an empty line or
// end of input picks the first.
func pickMatch[T any](in io.Reader, out io.Writer, matches []T, txt matchText[T]) (*T, error) {
	for i := range matches {
		fmt.Fprintf(out, "%2d) %s\n", i+1, txt.picked(&matches[i]))
	}
	fmt.Fprintf(out, "%s [1]: ", txt.prompt)
	line, _ := bufio.NewReader(in).ReadString('\n') //nolint:errcheck // empty/EOF -> default selection
	choice := strings.TrimSpace(line)
	if choice == "" {
		return &matches[0], nil
	}
	n, err := strconv.Atoi(choice)
	if err != nil || n < 1 || n > len(matches) {
		return nil, fmt.Errorf("invalid selection %q", choice)
	}
	return &matches[n-1], nil
}
