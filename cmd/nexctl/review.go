package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/drzero42/nexorious/internal/cliclient"
)

// reviewItem is one item an interactive review walks through.
type reviewItem struct {
	id     string
	title  string // shown, and searched for on IGDB
	detail string // a line under the title when set, e.g. the store URL
}

// review is an interactive review: for each item the user searches IGDB and
// picks a game, skips the item, goes to the next or quits. What a pick and a
// skip do, and how they read, is the caller's.
type review struct {
	search      func(query string) ([]cliclient.IGDBCandidate, error)
	match       func(item *reviewItem, igdbID int) error
	skip        func(item *reviewItem) error
	matchedVerb string             // after a pick: "<verb> <title> -> igdb <id>"
	matchFailed func(error) string // the line after a failed pick
}

// run reviews the items, reading the user's answers from in. End of input
// stops the review, mid-selection too.
func (r review) run(in io.Reader, out io.Writer, items []reviewItem) {
	lines := bufio.NewReader(in)
	for i := range items {
		item := &items[i]
		fmt.Fprintf(out, "\n%s\n", item.title)
		if item.detail != "" {
			fmt.Fprintf(out, "  %s\n", item.detail)
		}
		fmt.Fprint(out, "[s]earch IGDB / s[k]ip / [n]ext / [q]uit: ")
		line, err := lines.ReadString('\n')
		if err != nil {
			return
		}
		switch strings.TrimSpace(line) {
		case "s":
			if !r.searchAndMatch(lines, out, item) {
				return
			}
		case "k":
			if err := r.skip(item); err != nil {
				fmt.Fprintf(out, "skip error: %v\n", err)
				continue
			}
			fmt.Fprintf(out, "skipped %s\n", item.title)
		case "n":
		case "q":
			return
		default:
			fmt.Fprintln(out, "Unknown choice; skipping to next.")
		}
	}
}

// searchAndMatch searches IGDB for the item and matches the game the user
// picks. It reports false when the input ended before a pick.
func (r review) searchAndMatch(lines *bufio.Reader, out io.Writer, item *reviewItem) bool {
	games, err := r.search(item.title)
	if err != nil {
		fmt.Fprintf(out, "search failed: %v\n", err)
		return true
	}
	if len(games) == 0 {
		fmt.Fprintln(out, "No results found.")
		return true
	}
	for j, g := range games {
		fmt.Fprintf(out, "  %2d) %s (%s)\n", j+1, g.Title, g.ReleaseDate)
	}
	fmt.Fprint(out, "Select [1]: ")
	line, err := lines.ReadString('\n')
	if err != nil {
		return false
	}
	choice := strings.TrimSpace(line)
	sel := 1
	if choice != "" {
		n, err := strconv.Atoi(choice)
		if err != nil || n < 1 || n > len(games) {
			fmt.Fprintf(out, "invalid selection %q\n", choice)
			return true
		}
		sel = n
	}
	igdbID := games[sel-1].IgdbID
	if err := r.match(item, igdbID); err != nil {
		fmt.Fprintln(out, r.matchFailed(err))
		return true
	}
	fmt.Fprintf(out, "%s %s -> igdb %d\n", r.matchedVerb, item.title, igdbID)
	return true
}

// searchIGDB is a review's search: the first ten IGDB games for the query.
func searchIGDB(ctx context.Context, c *cliclient.Client, key string) func(string) ([]cliclient.IGDBCandidate, error) {
	return func(q string) ([]cliclient.IGDBCandidate, error) {
		res, err := c.SearchIGDB(ctx, key, q, 10)
		if err != nil {
			return nil, err
		}
		return res.Games, nil
	}
}
