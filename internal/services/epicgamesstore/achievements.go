package epicgamesstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// legendary 0.21 fetches a player's achievements for one namespace per run of
// `legendary achievements <app> --json`, and stores Epic's answer in
// achievements.json: the player's record under the namespace, or null when
// Epic has none. The command prints user_unlocked 0 in both cases, exits 0
// without asking Epic when the app has no achievement definitions or is
// unknown, and writes the file before it prints. So only the namespace's key
// in the file says Epic answered, whatever the exit code.

// achievementsFile is where legendary stores the player's achievements.
const achievementsFile = "achievements.json"

// errNotAnswered is a run of `legendary achievements` that ended without
// Epic's answer for the namespace.
var errNotAnswered = errors.New("epic: legendary got no achievements answer from Epic")

// FetchUnlocked runs `legendary achievements appName --json` and returns how
// many achievements the player has unlocked in namespace: nil when Epic has
// no player record. appName must be a game of namespace with achievement
// definitions. The run lists the library first, so every game whose sidecar
// alone is out of date gets placeholder metadata for it, as in listLibrary.
//
// It returns ErrAuthFailed when Epic refuses the sign-in, an error wrapping
// storefrontadapter.ErrRateLimited when Epic rate-limits the run past its
// retries, errSnapshotTainted when a placeholder could not be removed (logged
// here, and joined with ErrAuthFailed when Epic also refused the sign-in),
// and errNotAnswered for any other run that did not store Epic's answer.
func (s *session) FetchUnlocked(ctx context.Context, namespace, appName string) (*int, error) {
	if err := s.removeFile(achievementsFile); err != nil {
		return nil, err
	}
	var masks []mask
	remask := func() error {
		if err := s.unmask(masks); err != nil {
			return err
		}
		assets, err := s.readAssets()
		if err != nil {
			return err
		}
		// No game is held back; only stale sidecars are masked. Achievements
		// exist only from legendary 0.21 on.
		masks, err = s.mask(assets, nil, true)
		return err
	}
	_, _, runErr := s.runRetryingRateLimit(ctx, remask, "achievements", appName, "--json")
	if err := s.unmask(masks); err != nil {
		tainted := taintedSnapshot(ctx, err)
		if isSignInRefused(runErr) {
			return nil, errors.Join(ErrAuthFailed, tainted)
		}
		return nil, errors.Join(runErr, tainted)
	}
	if isSignInRefused(runErr) {
		return nil, ErrAuthFailed
	}
	record, answered, err := s.readPlayerRecord(namespace)
	if err != nil {
		return nil, errors.Join(runErr, err)
	}
	if answered {
		if record == nil {
			return nil, nil
		}
		return &record.TotalUnlocked, nil
	}
	if errors.Is(runErr, storefrontadapter.ErrRateLimited) {
		return nil, runErr
	}
	if runErr != nil {
		return nil, fmt.Errorf("%w: %w", errNotAnswered, runErr)
	}
	return nil, errNotAnswered
}

// playerRecord is the part of Epic's player record nexorious reads.
type playerRecord struct {
	TotalUnlocked int `json:"totalUnlocked"`
}

// readPlayerRecord reads namespace's entry from achievements.json: answered
// is false when it has none, and record is nil when Epic had no player record.
// A record without totalUnlocked is not an answer.
func (s *session) readPlayerRecord(namespace string) (record *playerRecord, answered bool, err error) {
	data, err := os.ReadFile(filepath.Join(s.legendaryDir(), achievementsFile)) //nolint:gosec // fixed file in the session dir
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("epic: read %s: %w", achievementsFile, err)
	}
	var byNamespace map[string]json.RawMessage
	if err := json.Unmarshal(data, &byNamespace); err != nil {
		return nil, false, fmt.Errorf("epic: parse %s: %w", achievementsFile, err)
	}
	raw, ok := byNamespace[namespace]
	if !ok {
		return nil, false, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, false, fmt.Errorf("epic: parse %s: %w", achievementsFile, err)
	}
	if fields == nil {
		return nil, true, nil
	}
	if _, ok := fields["totalUnlocked"]; !ok {
		return nil, false, nil
	}
	record = &playerRecord{}
	if err := json.Unmarshal(raw, record); err != nil {
		return nil, false, fmt.Errorf("epic: parse %s: %w", achievementsFile, err)
	}
	return record, true, nil
}

// removeFile removes a file from the session's legendary directory, if there.
func (s *session) removeFile(name string) error {
	err := os.Remove(filepath.Join(s.legendaryDir(), name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("epic: remove %s: %w", name, err)
	}
	return nil
}
