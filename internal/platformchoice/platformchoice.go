// Package platformchoice holds which Platforms a user is offered where they
// choose one. It is the only non-test Go code that writes
// user_platform_choices.
//
// A Platform is on for a user when they have a Copy on it, whatever they chose
// before; it is then locked and can't be turned off. Otherwise it is what they
// chose, and without a choice its default (platforms.on_by_default). Only
// choices are stored, so a Platform the user never touched follows its default
// in every release, and one whose last Copy is gone goes back to what it was.
//
// It is a display preference only: nothing on the server that takes a Platform
// (sync, imports, the user-game endpoints) asks this package.
package platformchoice

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// State is what a Platform is for one user.
type State struct {
	Enabled bool // offered where the user chooses a Platform
	Locked  bool // the user has a Copy on it, so it is on and can't be turned off
}

// UnknownPlatformError is a choice about a Platform that does not exist.
type UnknownPlatformError struct{ Platform string }

func (e *UnknownPlatformError) Error() string {
	return fmt.Sprintf("unknown platform %q", e.Platform)
}

// States returns the state of every Platform for the user, by its name.
func States(ctx context.Context, db bun.IDB, userID string) (map[string]State, error) {
	var rows []struct {
		Name    string `bun:"name"`
		Enabled bool   `bun:"enabled"`
		Locked  bool   `bun:"locked"`
	}
	err := db.NewRaw(`
		SELECT p.name, owned.platform IS NOT NULL AS locked,
		       owned.platform IS NOT NULL OR COALESCE(c.enabled, p.on_by_default) AS enabled
		FROM platforms p
		LEFT JOIN user_platform_choices c ON c.platform = p.name AND c.user_id = ?
		LEFT JOIN (SELECT DISTINCT ugp.platform
		           FROM user_game_platforms ugp
		           JOIN user_games ug ON ug.id = ugp.user_game_id
		           WHERE ug.user_id = ?) owned ON owned.platform = p.name`,
		userID, userID).Scan(ctx, &rows)
	if err != nil {
		return nil, fmt.Errorf("load platform states: %w", err)
	}
	states := make(map[string]State, len(rows))
	for _, r := range rows {
		states[r.Name] = State{Enabled: r.Enabled, Locked: r.Locked}
	}
	return states, nil
}

// Save stores the user's choices, by Platform name, and leaves their others
// alone. A locked Platform is passed over: it can't be changed. A name that is
// no Platform is an *UnknownPlatformError, and nothing is stored.
func Save(ctx context.Context, db bun.IDB, userID string, choices map[string]bool) error {
	states, err := States(ctx, db, userID)
	if err != nil {
		return err
	}
	var names []string
	var enabled []bool
	for _, name := range slices.Sorted(maps.Keys(choices)) {
		state, ok := states[name]
		if !ok {
			return &UnknownPlatformError{Platform: name}
		}
		if !state.Locked {
			names = append(names, name)
			enabled = append(enabled, choices[name])
		}
	}
	if len(names) == 0 {
		return nil
	}
	_, err = db.NewRaw(`
		INSERT INTO user_platform_choices (user_id, platform, enabled)
		SELECT ?, * FROM unnest(?::text[], ?::boolean[])
		ON CONFLICT (user_id, platform) DO UPDATE SET enabled = EXCLUDED.enabled`,
		userID, pgdialect.Array(names), pgdialect.Array(enabled)).Exec(ctx)
	if err != nil {
		return fmt.Errorf("save platform choices: %w", err)
	}
	return nil
}
