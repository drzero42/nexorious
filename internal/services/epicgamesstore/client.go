package epicgamesstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
)

// Client invokes the Legendary CLI as a subprocess to manage an Epic Games
// Store library. workDir is the value of LEGENDARY_WORK_DIR.
type Client struct {
	workDir string
}

// NewClient creates a new epic Client. workDir may be empty, in which case
// Configured() returns false and all operations return an error.
func NewClient(workDir string) *Client {
	return &Client{workDir: workDir}
}

// Configured reports whether LEGENDARY_WORK_DIR is set.
func (c *Client) Configured() bool {
	return c.workDir != ""
}

// EpicAccountInfo holds the account details extracted from legendary's user.json.
type EpicAccountInfo struct {
	DisplayName string
	AccountID   string
}

// ExternalGameEntry is a normalised game entry from the Epic library.
type ExternalGameEntry struct {
	ExternalID      string // legendary app_name
	Title           string
	Namespace       string
	CatalogItemID   string
	OwnershipStatus enum.OwnershipStatus // always owned
	// AchievementsTotal is how many achievements Epic lists for the game; nil
	// when it lists none (Epic's null and 0 alike) or legendary predates 0.21.
	AchievementsTotal *int
	// achievementDefs reports whether legendary holds the game's achievement
	// definitions, without which `legendary achievements` does not ask Epic.
	achievementDefs bool
}

// sessionPrefix names the private per-operation directories under workDir.
// Legacy per-user directories are named by user id, so they never collide.
const sessionPrefix = "session-"

// session is a private legendary config directory for one operation (a
// sign-in or a sync). Each operation gets a fresh one and removes it when it
// finishes, so credential files never outlive the operation, a sign-in never
// starts from stale files, and two operations for the same user never share
// files.
type session struct {
	dir string // XDG_CONFIG_HOME for legendary

	// run runs legendary; runLegendary, or a fake in tests.
	run func(ctx context.Context, subcommand string, args ...string) (stdout, stderr []byte, err error)
	// rateLimitWaits and rateLimitRetries bound the retries of runs Epic
	// rate-limits (runRetryingRateLimit); rateLimitRetries is what is left of
	// the sync's budget.
	rateLimitWaits   []time.Duration
	rateLimitRetries int
}

// openSession creates a fresh, empty session directory under workDir.
func (c *Client) openSession() (*session, error) {
	if !c.Configured() {
		return nil, fmt.Errorf("epic: legendary not configured (LEGENDARY_WORK_DIR unset)")
	}
	if err := os.MkdirAll(c.workDir, 0o750); err != nil {
		return nil, fmt.Errorf("epic: create work dir: %w", err)
	}
	dir, err := os.MkdirTemp(c.workDir, sessionPrefix+"*")
	if err != nil {
		return nil, fmt.Errorf("epic: create session dir: %w", err)
	}
	s := &session{dir: dir, rateLimitWaits: defaultRateLimitWaits, rateLimitRetries: defaultRateLimitRetries}
	if err := os.WriteFile(s.configFile(), []byte(legendaryConfig), 0o600); err != nil {
		closeSession(context.Background(), s)
		return nil, fmt.Errorf("epic: write legendary config: %w", err)
	}
	s.run = s.runLegendary
	return s, nil
}

// legendaryConfig is the config file every legendary run in a session reads
// instead of the config.ini in its config directory. It turns off legendary's
// update check, which a server that cannot reach api.legendary.gl waits on in
// every run.
const legendaryConfig = "[Legendary]\ndisable_update_check = true\n"

// configFile is the session's legendary config file. It sits outside
// legendary's config directory, so it never reaches the snapshot.
func (s *session) configFile() string {
	return filepath.Join(s.dir, "legendary-config.ini")
}

// Close removes the session directory and every file legendary wrote in it.
func (s *session) Close() error {
	return os.RemoveAll(s.dir)
}

// legendaryDir returns the directory legendary writes its config into
// (legendary appends "/legendary" to XDG_CONFIG_HOME itself).
func (s *session) legendaryDir() string {
	return filepath.Join(s.dir, "legendary")
}

// StaleSessionAge is how old a session directory must be before
// RemoveStaleSessions deletes it: longer than a sync dispatch may run (a test
// in internal/worker/tasks holds it to that), so an operation still running
// on another server that shares workDir is safe. A session directory's own
// modification time does not change while legendary works in it.
const StaleSessionAge = 3 * time.Hour

// RemoveStaleSessions deletes session directories older than olderThan. A
// session normally removes itself, so one that remains was left by a server
// that crashed mid-operation, and it still holds that user's legendary
// credentials. Only session directories are touched. A directory that can't
// be removed is logged and skipped; it returns how many were removed.
func (c *Client) RemoveStaleSessions(ctx context.Context, olderThan time.Duration) int {
	if !c.Configured() {
		return 0
	}
	entries, err := os.ReadDir(c.workDir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.WarnContext(ctx, "epic: list work dir for stale sessions failed", logging.KeyErr, err, logging.Cat(logging.CategoryConfig))
		}
		return 0
	}
	cutoff := time.Now().Add(-olderThan)
	removed := 0
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), sessionPrefix) {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(c.workDir, e.Name())); err != nil {
			slog.WarnContext(ctx, "epic: remove stale session dir failed", "dir", e.Name(), logging.KeyErr, err, logging.Cat(logging.CategoryConfig))
			continue
		}
		removed++
	}
	return removed
}

// closeSession removes a session directory, logging a failure: the operation's
// own result matters more to the caller than a leftover directory.
func closeSession(ctx context.Context, s interface{ Close() error }) {
	if err := s.Close(); err != nil {
		slog.ErrorContext(ctx, "epic: remove session dir failed", logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
	}
}

// Authenticate runs `legendary auth --code <code>` in a fresh session dir,
// reads user.json to extract account info, and returns it with the sign-in
// (SplitSnapshot's signIn: user.json alone). The sign-in must be stored in
// the DB by the caller. The session dir is removed before returning, whether
// or not sign-in succeeded.
func (c *Client) Authenticate(ctx context.Context, authCode string) (*EpicAccountInfo, map[string]string, error) {
	if !c.Configured() {
		return nil, nil, fmt.Errorf("epic: legendary not configured (LEGENDARY_WORK_DIR unset)")
	}
	if _, err := exec.LookPath("legendary"); err != nil {
		return nil, nil, fmt.Errorf("epic: legendary not found in PATH")
	}
	s, err := c.openSession()
	if err != nil {
		return nil, nil, err
	}
	defer closeSession(ctx, s)
	// legendary catches a refused code (and an Epic it cannot reach), logs
	// why to stderr and exits 0 without writing user.json; only a crash exits
	// non-zero. So a non-zero exit is the server's fault, and a clean exit
	// with no user.json is the code's.
	_, stderr, err := s.runLegendary(ctx, "auth", "--code", authCode)
	if err != nil {
		return nil, nil, err
	}
	info, err := s.readUserJSON()
	if errors.Is(err, fs.ErrNotExist) {
		if reason := legendaryErrorLines(stderr); reason != "" {
			return nil, nil, fmt.Errorf("%w: %s", ErrCodeRejected, reason)
		}
		return nil, nil, ErrCodeRejected
	}
	if err != nil {
		return nil, nil, fmt.Errorf("epic: read user.json after auth: %w", err)
	}
	snapshot, err := s.CaptureSnapshot()
	if err != nil {
		return nil, nil, fmt.Errorf("epic: capture snapshot after auth: %w", err)
	}
	signIn, _, _ := SplitSnapshot(snapshot)
	return info, signIn, nil
}

// GetLibrary lists the library with legendary (listLibrary: one or more runs
// of `legendary list --json`), parses the output, skips DLC entries, and
// streams results to onBatch. The caller is responsible for restoring the
// sign-in and metadata cache before calling this method and capturing them
// afterward, and must not store the capture when the error is
// errSnapshotTainted.
func (s *session) GetLibrary(ctx context.Context, onBatch func([]ExternalGameEntry) error) error {
	out, err := s.listLibrary(ctx)
	if err != nil {
		return err
	}

	entries, err := parseLegendaryList(out)
	if err != nil {
		return fmt.Errorf("epic: parse legendary list output: %w", err)
	}

	slog.InfoContext(ctx, "epic: library parsed", "after_dlc_filter", len(entries))

	if len(entries) == 0 {
		return nil
	}
	return onBatch(entries)
}

// parseLegendaryList parses `legendary list --json` output into owned-game
// entries. legendary nests the catalog fields under "metadata": the product
// namespace is metadata.namespace, NOT a top-level key, so it is read from there
// (it is the value Epic's productmapping is keyed by for store-link resolution).
// DLC entries are detected via metadata.mainGameItem — present and non-null only
// on DLC (it references the main game) — which is also how legendary's own
// Game.is_dlc is derived. The legacy top-level main_game_appname field legendary
// never emits, so it is not used. Since 0.21 an entry carries the game's
// achievements data, whose total_achievements Epic gives as null for a game
// without achievements.
func parseLegendaryList(out []byte) ([]ExternalGameEntry, error) {
	var raw []struct {
		AppName       string `json:"app_name"`
		AppTitle      string `json:"app_title"`
		CatalogItemID string `json:"catalog_item_id"`
		Metadata      struct {
			Namespace    string          `json:"namespace"`
			MainGameItem json.RawMessage `json:"mainGameItem"` // present & non-null on DLC entries
		} `json:"metadata"`
		Achievements *struct {
			Total        *int              `json:"total_achievements"`
			Achievements []json.RawMessage `json:"achievements"`
		} `json:"achievements"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	entries := make([]ExternalGameEntry, 0, len(raw))
	for _, r := range raw {
		if isDLC(r.Metadata.MainGameItem) {
			continue // skip DLC
		}
		e := ExternalGameEntry{
			ExternalID:      r.AppName,
			Title:           r.AppTitle,
			Namespace:       r.Metadata.Namespace,
			CatalogItemID:   r.CatalogItemID,
			OwnershipStatus: enum.OwnershipOwned,
		}
		if a := r.Achievements; a != nil && a.Total != nil && *a.Total > 0 {
			e.AchievementsTotal = a.Total
			e.achievementDefs = len(a.Achievements) > 0
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// isDLC reports whether a legendary entry's metadata.mainGameItem marks it as
// DLC. The field is present and non-null (a JSON object referencing the main
// game) only on DLC entries; main games omit it or carry null.
func isDLC(mainGameItem json.RawMessage) bool {
	trimmed := bytes.TrimSpace(mainGameItem)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

// Cleanup removes the per-user directory that versions before per-operation
// sessions left behind (workDir/<userID>), which still holds that user's
// legendary credentials. Sessions clean up after themselves, so this is the
// only Epic state a disconnect has to remove.
func (c *Client) Cleanup(_ context.Context, userID string) error {
	if !c.Configured() {
		return nil
	}
	if userID == "" || filepath.Base(userID) != userID || strings.HasPrefix(userID, ".") || strings.HasPrefix(userID, sessionPrefix) {
		return fmt.Errorf("epic: cleanup: unsafe user id %q", userID)
	}
	return os.RemoveAll(filepath.Join(c.workDir, userID))
}

// RestoreSnapshot writes each file from snapshot into the session's legendary
// config directory, creating subdirectories as needed.
func (s *session) RestoreSnapshot(snapshot map[string]string) error {
	legendaryDir := s.legendaryDir()
	for relPath, content := range snapshot {
		if filepath.IsAbs(relPath) || strings.Contains(relPath, "..") {
			return fmt.Errorf("epic: restore snapshot: unsafe path %q", relPath)
		}
		fullPath := filepath.Join(legendaryDir, relPath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o750); err != nil {
			return fmt.Errorf("epic: restore snapshot mkdir %s: %w", filepath.Dir(fullPath), err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o600); err != nil {
			return fmt.Errorf("epic: restore snapshot write %s: %w", relPath, err)
		}
	}
	return nil
}

// CaptureSnapshot reads all files from the session's legendary config directory
// into a map of relative-path → content, excluding *.lock, tmp/, manifests/
// and achievements.json: the player's achievements are fetched again on every
// sync, so storing them would only grow the snapshot.
// Returns an empty map (not an error) if the directory does not exist.
func (s *session) CaptureSnapshot() (map[string]string, error) {
	legendaryDir := s.legendaryDir()
	if _, err := os.Stat(legendaryDir); os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	snapshot := make(map[string]string)
	err := filepath.WalkDir(legendaryDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == "tmp" || name == "manifests" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".lock") || path == filepath.Join(legendaryDir, achievementsFile) {
			return nil
		}
		relPath, err := filepath.Rel(legendaryDir, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path) //nolint:gosec // path comes from WalkDir over the per-user legendary config dir, not user input
		if err != nil {
			return fmt.Errorf("epic: capture snapshot read %s: %w", relPath, err)
		}
		snapshot[relPath] = string(content)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("epic: capture snapshot walk: %w", err)
	}
	return snapshot, nil
}

// ErrCodeRejected is returned by Authenticate when legendary ran, did not sign
// in and exited cleanly: Epic refused the code or could not be reached. The
// error carries legendary's reason, never the code. Every other Authenticate
// error is a fault on the server's side.
var ErrCodeRejected = errors.New("epic: legendary rejected the auth code")

// ErrAuthFailed is returned by GetLibrary when legendary reports that Epic
// refused the stored sign-in. Legendary deletes user.json when it does, so
// the captured snapshot then has no refresh token (see signInProblem).
var ErrAuthFailed = errors.New("epic: legendary authentication failed")

// signInRefusedLine is the one ERROR line legendary logs on the list path
// when Epic refuses the stored sign-in. It follows any errorCode Epic returns
// from its token endpoint with a status below 500, and any 4xx without one.
const signInRefusedLine = "Stored credentials are no longer valid! Please login again."

// isSignInRefused reports whether err is legendary exiting non-zero because
// Epic refused the stored sign-in. It reads only legendary's own ERROR and
// CRITICAL lines, so an INFO or WARNING line, a traceback, or our own error
// text never decides it. An error that is not a *legendaryExitError
// (legendary not on PATH, a context cancelled before it ran) never is one.
func isSignInRefused(err error) bool {
	exitErr, ok := errors.AsType[*legendaryExitError](err)
	if !ok {
		return false
	}
	for line := range strings.SplitSeq(exitErr.stderr, "\n") {
		if msg, ok := errorMessage(line); ok && msg == signInRefusedLine {
			return true
		}
	}
	return false
}

// signInProblem says why snapshot holds no sign-in legendary can use, or ""
// when it does: a user.json that is a JSON object whose refresh_token is a
// non-empty string. Legendary needs nothing else from user.json to try to
// sign in. The reason names only the file, never its contents, so it is safe
// to log.
func signInProblem(snapshot map[string]string) string {
	raw, ok := snapshot[userJSONFile]
	if !ok {
		return "no " + userJSONFile
	}
	var u userJSON
	if err := json.Unmarshal([]byte(raw), &u); err != nil || u.RefreshToken == "" {
		return userJSONFile + " has no refresh token"
	}
	return ""
}

// legendaryExitError is legendary exiting non-zero: it crashed, or (for a
// subcommand other than auth) refused.
type legendaryExitError struct{ subcommand, stderr string }

func (e *legendaryExitError) Error() string {
	return "epic: legendary " + e.subcommand + ": " + e.stderr
}

// runLegendary executes `legendary --config-file <configFile> <subcommand>
// <args>`, setting XDG_CONFIG_HOME to the session directory. It returns stdout and stderr on
// success, a *legendaryExitError with stderr on non-zero exit, or the exec
// error. Errors name only the subcommand: args can carry the user's auth code
// (#1528).
func (s *session) runLegendary(ctx context.Context, subcommand string, args ...string) (stdout, stderr []byte, err error) {
	cmd := exec.CommandContext(ctx, "legendary", append([]string{"--config-file", s.configFile(), subcommand}, args...)...) //nolint:gosec // fixed binary; args are internally-constructed legendary subcommands, not user input
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+s.dir)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	logPeakMemory(ctx, subcommand, cmd.ProcessState)
	if err != nil {
		if exitErr := (*exec.ExitError)(nil); errors.As(err, &exitErr) {
			return nil, nil, &legendaryExitError{subcommand: subcommand, stderr: strings.TrimSpace(errBuf.String())}
		}
		return nil, nil, fmt.Errorf("epic: legendary %s: %w", subcommand, err)
	}
	return out, errBuf.Bytes(), nil
}

// logPeakMemory logs at debug the peak resident memory of a finished
// legendary run, read from its rusage: it shares the container's memory limit
// with the server, and the gap serve leaves for it is sized from this (#1729).
// state is nil when legendary never started.
func logPeakMemory(ctx context.Context, subcommand string, state *os.ProcessState) {
	if state == nil {
		return
	}
	if ru, ok := state.SysUsage().(*syscall.Rusage); ok {
		slog.DebugContext(ctx, "legendary run finished", logging.KeyOperation, subcommand,
			"peak_rss_bytes", ru.Maxrss*1024) // Linux reports Maxrss in KiB
	}
}

// legendaryErrorLines returns the ERROR and CRITICAL lines of legendary's
// log output, which say why it failed, joined by "; ". Without any it
// returns the whole output, trimmed.
func legendaryErrorLines(stderr []byte) string {
	lines := errorLines(stderr)
	if len(lines) == 0 {
		return strings.TrimSpace(string(stderr))
	}
	return strings.Join(lines, "; ")
}

// errorLines returns the ERROR and CRITICAL lines of legendary's log output,
// trimmed.
func errorLines(stderr []byte) []string {
	var lines []string
	for line := range strings.SplitSeq(string(stderr), "\n") {
		if _, ok := errorMessage(line); ok {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

// errorLevelMarkers are how legendary's log lines name the ERROR and CRITICAL
// levels, after the logger name: "[Core] ERROR: <message>".
var errorLevelMarkers = []string{"] ERROR: ", "] CRITICAL: "}

// errorMessage returns the message of an ERROR or CRITICAL line of
// legendary's log output, and false for any other line.
func errorMessage(line string) (string, bool) {
	for _, marker := range errorLevelMarkers {
		if _, msg, ok := strings.Cut(line, marker); ok {
			return strings.TrimSpace(msg), true
		}
	}
	return "", false
}

// userJSONFile is legendary's sign-in file, relative to its config directory.
const userJSONFile = "user.json"

// userJSON is the part of legendary's user.json nexorious reads. A
// refresh_token that is not a string fails to decode.
type userJSON struct {
	DisplayName  string `json:"displayName"`
	AccountID    string `json:"account_id"`
	RefreshToken string `json:"refresh_token"`
}

func (s *session) readUserJSON() (*EpicAccountInfo, error) {
	path := filepath.Join(s.legendaryDir(), userJSONFile)
	data, err := os.ReadFile(path) //nolint:gosec // path is an internally-derived legendary config path, not user input
	if err != nil {
		return nil, fmt.Errorf("epic: read user.json: %w", err)
	}
	var u userJSON
	if err := json.Unmarshal(data, &u); err != nil {
		return nil, fmt.Errorf("epic: parse user.json: %w", err)
	}
	if u.DisplayName == "" && u.AccountID == "" {
		return nil, fmt.Errorf("epic: user.json missing displayName and account_id")
	}
	return &EpicAccountInfo{DisplayName: u.DisplayName, AccountID: u.AccountID}, nil
}
