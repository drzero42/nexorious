package epicgamesstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// legendary fetches a game's metadata (and, since 0.21, its achievements from
// Epic's store GraphQL endpoint) whenever it decides the metadata it has is
// out of date, on 16 threads with no throttling. On a large library that burst
// gets rate-limited by Epic (#1702). legendary has no option to bound it, so
// listLibrary bounds what each run sees as out of date: every game outside
// the current batch gets placeholder metadata in the session directory, and
// the library is fetched in as many runs of `legendary list` as it takes.
// Every placeholder is removed again before the snapshot is captured.

// metadataBatchSize is how many games one legendary run fetches metadata for.
// Runs of 25 back to back were never rate-limited on a 558-game library.
const metadataBatchSize = 25

// defaultBatchInterval is how far apart the list runs of a sync start. Every
// run is a new process that opens up to 16 connections to each of two hosts
// of Epic's, and looks the host up for each, for IPv4 and IPv6: about 70 DNS
// queries that nothing in the container image caches. Back to back, the runs
// of a library of 350 games used up a resolver that allows 1000 queries a
// minute, and the sync failed (#2180). This keeps them to about 600, leaving
// room for the host's other queries.
const defaultBatchInterval = 7 * time.Second

// defaultRateLimitWaits are how long a run that Epic rate-limited waits
// before each retry; after the last, a list run fails the sync with
// storefrontadapter.ErrRateLimited, and an achievements run ends the
// achievements runs. Epic lifts its block about a second after
// the requests stop, so the first wait is already generous.
var defaultRateLimitWaits = []time.Duration{10 * time.Second, 30 * time.Second, 60 * time.Second}

// defaultRateLimitRetries bounds the retries of a whole sync, its list and
// achievements runs together, so a sync Epic keeps rate-limiting does not
// spend its time waiting.
const defaultRateLimitRetries = 8

// errSnapshotTainted is returned by GetLibrary when a placeholder could not be
// removed from the session directory, so the captured snapshot must not be
// stored.
var errSnapshotTainted = errors.New("epic: placeholder metadata could not be removed")

// taintedSnapshot logs that a placeholder could not be removed, the one line
// for that failure, and returns cause wrapped in errSnapshotTainted. The
// failure is local, not Epic's, so the line carries no error category.
func taintedSnapshot(ctx context.Context, cause error) error {
	slog.ErrorContext(ctx, "epic: placeholder metadata not removed; snapshot not stored",
		logging.KeySource, epicSource, logging.KeyErr, cause)
	return fmt.Errorf("%w: %w", errSnapshotTainted, cause)
}

// placeholderKey marks the achievements placeholder. legendary reads only
// the keys it knows, so a placeholder still counts as achievements data to it,
// while needsFetch can tell it from Epic's (which may have null totals).
const placeholderKey = "nexorious_placeholder"

var (
	placeholderAchievements = json.RawMessage(`{"` + placeholderKey + `":true}`)
	// placeholderInstalledJSON makes `list-installed --check-updates` fetch
	// the Windows asset list, which it does only for installed platforms.
	placeholderInstalledJSON = []byte(`{"nexorious-placeholder":{"app_name":"nexorious-placeholder","install_path":"","title":"","version":"","platform":"Windows"}}`)
)

const (
	assetsFile    = "assets.json"
	installedFile = "installed.json"
	aliasesFile   = "aliases.json"
	metadataDir   = "metadata"
)

var (
	versionPattern       = regexp.MustCompile(`version "(\d+)\.(\d+)`)
	fetchingCountPattern = regexp.MustCompile(`Fetching metadata for (\d+) app\(s\)\.`)
)

// rateLimitedLine starts the last line of legendary's traceback when Epic
// answers 429; legendary logs no ERROR line for it.
const rateLimitedLine = "requests.exceptions.HTTPError: 429 "

// isRateLimited reports whether err is legendary crashing on a 429 from Epic.
func isRateLimited(err error) bool {
	exitErr, ok := errors.AsType[*legendaryExitError](err)
	if !ok {
		return false
	}
	lines := strings.Split(strings.TrimSpace(exitErr.stderr), "\n")
	return strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), rateLimitedLine)
}

// legendaryNewFetchRules reports whether the installed legendary is 0.21 or
// later, which also refetches a game's metadata for missing achievements data
// or a stale sidecar. One whose version can't be read is assumed to be.
func (s *session) legendaryNewFetchRules(ctx context.Context) bool {
	out, _, err := s.run(ctx, "--version")
	if err == nil {
		if m := versionPattern.FindSubmatch(out); m != nil {
			major, _ := strconv.Atoi(string(m[1])) //nolint:errcheck // the pattern matched digits
			minor, _ := strconv.Atoi(string(m[2])) //nolint:errcheck // the pattern matched digits
			return major > 0 || minor >= 21
		}
	}
	slog.WarnContext(ctx, "epic: legendary version unreadable; assuming 0.21 or later",
		logging.KeySource, epicSource, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
	return true
}

// runRetryingRateLimit runs legendary, and when Epic rate-limits it waits and
// runs it again, up to len(s.rateLimitWaits) times and while the sync's retry
// budget lasts; after that it returns storefrontadapter.ErrRateLimited.
// prepare, when not nil, runs before every attempt: a blocked run may have
// fetched some games, which changes what the next must mask.
func (s *session) runRetryingRateLimit(ctx context.Context, prepare func() error, subcommand string, args ...string) (stdout, stderr []byte, err error) {
	for attempt := 0; ; attempt++ {
		if prepare != nil {
			if err := prepare(); err != nil {
				return nil, nil, err
			}
		}
		stdout, stderr, err = s.run(ctx, subcommand, args...)
		if err == nil || !isRateLimited(err) {
			return stdout, stderr, err
		}
		if attempt >= len(s.rateLimitWaits) || s.rateLimitRetries <= 0 {
			return nil, nil, fmt.Errorf("%w: Epic is rate-limiting legendary %s after %d retries", storefrontadapter.ErrRateLimited, subcommand, attempt)
		}
		s.rateLimitRetries--
		wait := s.rateLimitWaits[attempt]
		slog.WarnContext(ctx, "epic: Epic rate-limited legendary; retrying",
			logging.KeySource, epicSource, "wait", wait.String(), "attempt", attempt+1,
			logging.Cat(logging.CategoryExternalAPI))
		if err := sleep(ctx, wait); err != nil {
			return nil, nil, err
		}
	}
}

// sleep waits for d, or until ctx ends and returns its error.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// lookupHostPattern finds the host in a line that reports a failed DNS lookup;
// its quotes are escaped when legendary logs the error's repr.
var lookupHostPattern = regexp.MustCompile(`host=\\?'([^'\\]+)`)

// nameLookupHost returns the host whose DNS lookup failure ended the run that
// wrote stderr, or "" when it ended for another reason. legendary crashes with
// the failure on its traceback's last line, or, signing in, logs it as an
// ERROR.
func nameLookupHost(stderr string) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	for _, line := range append(errorLines([]byte(stderr)), lines[len(lines)-1]) {
		if !strings.Contains(line, "NameResolutionError") {
			continue
		}
		if m := lookupHostPattern.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	return ""
}

// nameLookupFailure returns err, or, when it is legendary ending on a failed
// DNS lookup, a short error wrapping storefrontadapter.ErrNameLookup in its
// place, logging legendary's output: the user is shown the error's text.
func nameLookupFailure(ctx context.Context, err error) error {
	exitErr, ok := errors.AsType[*legendaryExitError](err)
	if !ok {
		return err
	}
	host := nameLookupHost(exitErr.stderr)
	if host == "" {
		return err
	}
	slog.ErrorContext(ctx, "epic: legendary could not look up a server of Epic's",
		logging.KeySource, epicSource, "host", host, logging.KeyErr, err,
		logging.Cat(logging.CategoryExternalAPI))
	return fmt.Errorf("epic: %w: %s", storefrontadapter.ErrNameLookup, host)
}

// listLibrary returns the output of `legendary list --json` for the whole
// library, fetching metadata for at most metadataBatchSize games per run and
// starting the runs s.batchInterval apart.
// Before it returns, success or not, every game outside the batches that
// legendary fetched has its metadata back as it was (or none), so no
// placeholder reaches the snapshot. legendary builds aliases.json from every
// game's title, placeholders included: a failed sync puts it back as it was,
// and a successful one that used placeholders removes it, so legendary
// rebuilds it from real titles the next time it runs.
func (s *session) listLibrary(ctx context.Context) (out []byte, err error) {
	newRules := s.legendaryNewFetchRules(ctx)
	if err := s.updateAssets(ctx); err != nil {
		return nil, err
	}
	assets, err := s.readAssets()
	if err != nil {
		return nil, err
	}

	var pending []string
	for _, a := range assets {
		meta, err := s.readMeta(a.name)
		if err != nil {
			return nil, err
		}
		if needsFetch(a, meta, newRules) {
			pending = append(pending, a.name)
		}
	}
	slices.Sort(pending)
	batches := slices.Collect(slices.Chunk(pending, metadataBatchSize))
	if len(batches) == 0 {
		batches = [][]string{nil}
	}
	if len(pending) > 0 {
		slog.InfoContext(ctx, "epic: fetching game metadata in batches",
			logging.KeySource, epicSource, "games", len(pending), "batches", len(batches))
	}

	aliases, err := s.saveFile(aliasesFile)
	if err != nil {
		return nil, err
	}
	var masks []mask
	defer func() {
		restoreErr := s.unmask(masks)
		switch {
		case err != nil:
			restoreErr = errors.Join(restoreErr, aliases.restore())
		case len(batches) > 1:
			restoreErr = errors.Join(restoreErr, savedFile{s: s, name: aliasesFile}.restore())
		}
		if restoreErr != nil {
			out, err = nil, errors.Join(err, taintedSnapshot(ctx, restoreErr))
		}
	}()

	later := make(map[string]bool, len(pending))
	for _, name := range pending {
		later[name] = true
	}
	var started time.Time // the last run, a retry included
	for i, batch := range batches {
		if i > 0 {
			if err := sleep(ctx, s.batchInterval-time.Since(started)); err != nil {
				return nil, err
			}
		}
		for _, name := range batch {
			delete(later, name)
		}
		remask := func() error {
			if err := s.unmask(masks); err != nil {
				return err
			}
			var err error
			masks, err = s.mask(assets, later, newRules)
			started = time.Now()
			return err
		}
		var stderr []byte
		out, stderr, err = s.runRetryingRateLimit(ctx, remask, "list", "--json")
		if isSignInRefused(err) {
			return nil, ErrAuthFailed
		}
		if err != nil {
			return nil, nameLookupFailure(ctx, err)
		}
		if m := fetchingCountPattern.FindSubmatch(stderr); m != nil {
			if n, _ := strconv.Atoi(string(m[1])); n > len(batch) { //nolint:errcheck // the pattern matched digits
				slog.WarnContext(ctx, "epic: legendary fetched more metadata than the batch",
					logging.KeySource, epicSource, "batch", len(batch), "fetched", n,
					logging.Cat(logging.CategoryExternalAPI))
			}
		}
	}
	return out, nil
}

// updateAssets fetches the Windows asset list into assets.json without
// fetching any metadata: `list-installed --check-updates` does that for the
// platforms in installed.json, which holds only a placeholder for the run.
// It logs in, so a sign-in Epic refuses ends here with ErrAuthFailed. When
// installed.json cannot be put back, the error wraps errSnapshotTainted too.
func (s *session) updateAssets(ctx context.Context) error {
	installed, err := s.saveFile(installedFile)
	if err != nil {
		return err
	}
	if err := s.writeFile(installedFile, placeholderInstalledJSON); err != nil {
		return err
	}
	_, stderr, runErr := s.runRetryingRateLimit(ctx, nil, "list-installed", "--check-updates", "--json")
	// legendary logs a failed login here and, on this path, goes on with exit 0.
	refused := isSignInRefused(runErr) ||
		(runErr == nil && isSignInRefused(&legendaryExitError{subcommand: "list-installed", stderr: string(stderr)}))
	if runErr == nil && nameLookupHost(string(stderr)) != "" {
		runErr = &legendaryExitError{subcommand: "list-installed", stderr: string(stderr)}
	}
	if !refused {
		runErr = nameLookupFailure(ctx, runErr)
	}
	if err := installed.restore(); err != nil {
		tainted := taintedSnapshot(ctx, err)
		if refused {
			return errors.Join(ErrAuthFailed, tainted)
		}
		return errors.Join(runErr, tainted)
	}
	if refused {
		return ErrAuthFailed
	}
	if runErr != nil {
		return runErr
	}
	if lines := errorLines(stderr); len(lines) > 0 {
		return fmt.Errorf("epic: legendary list-installed: %s", strings.Join(lines, "; "))
	}
	return nil
}

// appAssets is one game's assets from assets.json.
type appAssets struct {
	name       string
	raw        map[string]json.RawMessage // platform → asset, as legendary stores it
	builds     map[string]string          // platform → build version
	sidecarRev int                        // the Windows asset's sidecar revision
}

// readAssets reads assets.json into one entry per game, skipping Unreal
// Engine assets as `legendary list` does. No assets.json means no games.
func (s *session) readAssets() ([]*appAssets, error) {
	data, err := os.ReadFile(filepath.Join(s.legendaryDir(), assetsFile)) //nolint:gosec // fixed file in the session dir
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("epic: read %s: %w", assetsFile, err)
	}
	var byPlatform map[string][]json.RawMessage
	if err := json.Unmarshal(data, &byPlatform); err != nil {
		return nil, fmt.Errorf("epic: parse %s: %w", assetsFile, err)
	}
	apps := map[string]*appAssets{}
	ue := map[string]bool{}
	for platform, list := range byPlatform {
		for _, raw := range list {
			var a struct {
				AppName      string `json:"app_name"`
				BuildVersion string `json:"build_version"`
				Namespace    string `json:"namespace"`
				SidecarRev   int    `json:"sidecar_rev"`
			}
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, fmt.Errorf("epic: parse %s: %w", assetsFile, err)
			}
			if !validAppName(a.AppName) {
				continue
			}
			app := apps[a.AppName]
			if app == nil {
				app = &appAssets{name: a.AppName, raw: map[string]json.RawMessage{}, builds: map[string]string{}}
				apps[a.AppName] = app
			}
			app.raw[platform] = raw
			app.builds[platform] = a.BuildVersion
			if platform == "Windows" {
				app.sidecarRev = a.SidecarRev
			}
			if a.Namespace == "ue" {
				ue[a.AppName] = true
			}
		}
	}
	out := make([]*appAssets, 0, len(apps))
	for name, app := range apps {
		if !ue[name] {
			out = append(out, app)
		}
	}
	slices.SortFunc(out, func(a, b *appAssets) int { return strings.Compare(a.name, b.name) })
	return out, nil
}

// validAppName reports whether name is safe as a metadata file name.
func validAppName(name string) bool {
	return name != "" && filepath.Base(name) == name && !strings.HasPrefix(name, ".")
}

// gameMeta is a game's metadata file: its raw fields, and the ones that
// decide whether legendary fetches it.
type gameMeta struct {
	raw          map[string]json.RawMessage
	builds       map[string]string // platform → build version
	sidecarRev   int               // 0 without a sidecar
	achievements bool              // holds Epic's achievements data
}

// readMeta reads a game's metadata file; nil when there is none.
func (s *session) readMeta(name string) (*gameMeta, error) {
	data, err := os.ReadFile(s.metaPath(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("epic: read metadata of %s: %w", name, err)
	}
	m := &gameMeta{builds: map[string]string{}}
	if err := json.Unmarshal(data, &m.raw); err != nil {
		return nil, fmt.Errorf("epic: parse metadata of %s: %w", name, err)
	}
	type asset struct {
		BuildVersion string `json:"build_version"`
	}
	var infos map[string]asset
	if raw, ok := m.raw["asset_infos"]; ok {
		if err := json.Unmarshal(raw, &infos); err != nil {
			return nil, fmt.Errorf("epic: parse metadata of %s: %w", name, err)
		}
	} else {
		// legendary migrates the old single asset_info to Windows.
		var a asset
		if raw, ok := m.raw["asset_info"]; ok {
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, fmt.Errorf("epic: parse metadata of %s: %w", name, err)
			}
		}
		infos = map[string]asset{"Windows": a}
	}
	for p, a := range infos {
		m.builds[p] = a.BuildVersion
	}
	var sidecar map[string]any
	if raw, ok := m.raw["sidecar"]; ok && json.Unmarshal(raw, &sidecar) == nil && len(sidecar) > 0 {
		if rev, ok := sidecar["rev"].(float64); ok {
			m.sidecarRev = int(rev)
		}
	}
	m.achievements = realAchievements(m.raw["achievements"])
	return m, nil
}

// realAchievements reports whether raw holds achievements data Epic returned:
// legendary refetches for a value Python reads as false, and the adapter's
// placeholder is not Epic's.
func realAchievements(raw json.RawMessage) bool {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return false
	}
	switch t := v.(type) {
	case map[string]any:
		_, placeholder := t[placeholderKey]
		return len(t) > 0 && !placeholder
	case []any:
		return len(t) > 0
	case string:
		return t != ""
	case bool:
		return t
	case float64:
		return t != 0
	}
	return false
}

// buildChanged reports whether legendary sees a's build as changed from
// meta's: a platform's build differs, or meta has none for it.
func buildChanged(a *appAssets, meta *gameMeta) bool {
	for p, build := range a.builds {
		if have, ok := meta.builds[p]; !ok || have != build {
			return true
		}
	}
	return false
}

// sidecarStale reports whether legendary 0.21 would fetch a for its sidecar.
func sidecarStale(a *appAssets, meta *gameMeta) bool {
	return a.sidecarRev > 0 && meta.sidecarRev != a.sidecarRev
}

// needsFetch reports whether `legendary list` fetches a's metadata, leaving
// out a stale sidecar, which Nexorious does not use.
func needsFetch(a *appAssets, meta *gameMeta, newRules bool) bool {
	if meta == nil || buildChanged(a, meta) {
		return true
	}
	return newRules && !meta.achievements
}

// mask is a metadata file changed for one run, and what it held before.
type mask struct {
	name     string
	original []byte // nil: there was no file
	written  []byte
}

// mask writes placeholder metadata so the next `legendary list` fetches no
// game in later and fetches no game for its sidecar alone.
func (s *session) mask(assets []*appAssets, later map[string]bool, newRules bool) ([]mask, error) {
	var masks []mask
	for _, a := range assets {
		meta, err := s.readMeta(a.name)
		if err != nil {
			return masks, err
		}
		var doc map[string]json.RawMessage
		switch {
		case later[a.name] && meta == nil:
			infos, err := json.Marshal(a.raw)
			if err != nil {
				return masks, fmt.Errorf("epic: placeholder asset_infos of %s: %w", a.name, err)
			}
			title, err := json.Marshal(a.name)
			if err != nil {
				return masks, fmt.Errorf("epic: placeholder title of %s: %w", a.name, err)
			}
			doc = map[string]json.RawMessage{
				"app_name": title, "app_title": title, "metadata": json.RawMessage(`{}`),
				"asset_infos": infos, "base_urls": json.RawMessage(`[]`),
				"sidecar": json.RawMessage(`null`), "achievements": placeholderAchievements,
			}
			meta = &gameMeta{} // its sidecar is missing
		case later[a.name]:
			doc = maps.Clone(meta.raw)
			if buildChanged(a, meta) {
				infos, err := json.Marshal(a.raw)
				if err != nil {
					return masks, fmt.Errorf("epic: placeholder asset_infos of %s: %w", a.name, err)
				}
				doc["asset_infos"] = infos
			}
			if newRules && !meta.achievements {
				doc["achievements"] = placeholderAchievements
			}
		case newRules && meta != nil && sidecarStale(a, meta):
			doc = maps.Clone(meta.raw)
		default:
			continue
		}
		if newRules && sidecarStale(a, meta) {
			doc["sidecar"] = json.RawMessage(fmt.Sprintf(`{"config":{},"rev":%d}`, a.sidecarRev))
		}
		written, err := json.Marshal(doc)
		if err != nil {
			return masks, fmt.Errorf("epic: placeholder metadata of %s: %w", a.name, err)
		}
		original, err := os.ReadFile(s.metaPath(a.name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return masks, fmt.Errorf("epic: read metadata of %s: %w", a.name, err)
		}
		if err := os.MkdirAll(filepath.Join(s.legendaryDir(), metadataDir), 0o750); err != nil {
			return masks, fmt.Errorf("epic: create metadata dir: %w", err)
		}
		if err := os.WriteFile(s.metaPath(a.name), written, 0o600); err != nil {
			return masks, fmt.Errorf("epic: write placeholder metadata of %s: %w", a.name, err)
		}
		masks = append(masks, mask{name: a.name, original: original, written: written})
	}
	return masks, nil
}

// unmask gives every masked game back the metadata it had, or none, unless
// legendary has since replaced the placeholder with metadata it fetched.
func (s *session) unmask(masks []mask) error {
	var errs []error
	for _, m := range masks {
		path := s.metaPath(m.name)
		current, err := os.ReadFile(path) //nolint:gosec // app name checked by validAppName
		if errors.Is(err, fs.ErrNotExist) {
			if m.original == nil {
				continue
			}
		} else if err != nil {
			errs = append(errs, fmt.Errorf("epic: read metadata of %s: %w", m.name, err))
			continue
		} else if !bytes.Equal(current, m.written) {
			continue
		}
		if m.original == nil {
			err = os.Remove(path)
		} else {
			err = os.WriteFile(path, m.original, 0o600)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("epic: restore metadata of %s: %w", m.name, err))
		}
	}
	return errors.Join(errs...)
}

func (s *session) metaPath(name string) string {
	return filepath.Join(s.legendaryDir(), metadataDir, name+".json")
}

// savedFile is a file in the session's legendary directory as it was.
type savedFile struct {
	s       *session
	name    string
	content []byte // nil: there was no file
}

func (s *session) saveFile(name string) (savedFile, error) {
	content, err := os.ReadFile(filepath.Join(s.legendaryDir(), name)) //nolint:gosec // fixed file in the session dir
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return savedFile{}, fmt.Errorf("epic: read %s: %w", name, err)
	}
	return savedFile{s: s, name: name, content: content}, nil
}

// restore puts the file back as it was, or removes it if there was none.
func (f savedFile) restore() error {
	if f.content == nil {
		return f.s.removeFile(f.name)
	}
	return f.s.writeFile(f.name, f.content)
}

func (s *session) writeFile(name string, content []byte) error {
	if err := os.MkdirAll(s.legendaryDir(), 0o750); err != nil {
		return fmt.Errorf("epic: create legendary dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(s.legendaryDir(), name), content, 0o600); err != nil {
		return fmt.Errorf("epic: write %s: %w", name, err)
	}
	return nil
}
