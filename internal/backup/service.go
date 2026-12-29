package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/logging"
)

// ErrOperationInProgress is returned when a backup or restore operation is already running.
var ErrOperationInProgress = errors.New("a backup or restore operation is already in progress")

// ErrNotFound is returned when a requested backup archive does not exist.
var ErrNotFound = errors.New(apierror.New(apierror.BackupNotFound).Message())

// ErrInvalidBackupID is returned when a backup ID is empty or could escape the
// backup directory via path traversal. The error that wraps it is the
// *apierror.Error the API answers with.
var ErrInvalidBackupID = errors.New("not a single file name")

// IncompatibleBackupError indicates a backup cannot be restored by this binary
// because of a version/compatibility mismatch — too old to adopt (predates
// v0.17.1), created by a newer Nexorious, or an unknown archive format. Reason
// is the coded API error restore handlers answer with, rather than a generic
// "restore failed", because the operator can act on it (upgrade the source,
// use a different backup, or export/import). Distinct from genuine
// corruption/internal errors, which stay opaque 500s. The module always sets
// Reason; one without it is answered as an unexpected failure.
type IncompatibleBackupError struct{ Reason *apierror.Error }

func (e *IncompatibleBackupError) Error() string {
	if e.Reason == nil {
		return "incompatible backup"
	}
	return e.Reason.Message()
}

// Service handles backup create/list/delete/validate/restore operations.
//
// mu is the service lock. A backup, a deletion, a retention run and a change of
// the backup schedule each hold it while they run; a restore takes it and, once
// it has written the restore marker, never releases it: the process restarts
// instead (see restore).
type Service struct {
	db          *bun.DB
	databaseURL string
	backupPath  string
	storagePath string
	appVersion  string
	mu          sync.Mutex

	hooks        RestoreHooks
	maxMigration string
	minMigration string
}

// NewService creates a new backup service.
func NewService(db *bun.DB, databaseURL, backupPath, storagePath, appVersion string) *Service {
	return &Service{
		db:          db,
		databaseURL: databaseURL,
		backupPath:  backupPath,
		storagePath: storagePath,
		appVersion:  appVersion,
	}
}

// SetMigrationWindow sets the range of migration versions a backup may have to
// be restorable by this binary: not newer than maxMigration, not older than
// minMigration. Empty means unbounded.
func (s *Service) SetMigrationWindow(maxMigration, minMigration string) {
	s.maxMigration = maxMigration
	s.minMigration = minMigration
}

// MigrationWindow returns what SetMigrationWindow set.
func (s *Service) MigrationWindow() (maxMigration, minMigration string) {
	return s.maxMigration, s.minMigration
}

// Exclusive runs fn under the service lock, or returns ErrOperationInProgress
// without running it when a backup, restore or deletion holds the lock. A
// change of the backup schedule goes through it, so none is made during a
// restore.
func (s *Service) Exclusive(fn func() error) error {
	if !s.mu.TryLock() {
		return ErrOperationInProgress
	}
	defer s.mu.Unlock()
	return fn()
}

// CreateBackup creates a backup archive and returns the backup ID.
// backupType is TypeManual or TypeScheduled.
func (s *Service) CreateBackup(ctx context.Context, backupType string) (string, error) {
	if !s.mu.TryLock() {
		return "", ErrOperationInProgress
	}
	defer s.mu.Unlock()
	// Once started, a backup finishes also when the request that asked for it
	// is gone.
	return s.createBackupLocked(context.WithoutCancel(ctx), backupType)
}

// createBackupLocked is CreateBackup for a caller that holds the lock.
func (s *Service) createBackupLocked(ctx context.Context, backupType string) (string, error) {
	id, err := newBackupID()
	if err != nil {
		return "", err
	}

	tmpDir, err := os.MkdirTemp("", "nexorious-backup-*")
	if err != nil {
		return "", fmt.Errorf("create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	backupDir := filepath.Join(tmpDir, id)
	if err := os.MkdirAll(backupDir, 0o750); err != nil {
		return "", fmt.Errorf("create backup dir: %w", err)
	}

	manifest := Manifest{
		Version:    ManifestVersion,
		CreatedAt:  time.Now().UTC(),
		AppVersion: s.appVersion,
		BackupType: backupType,
	}
	if err := dumpDatabase(ctx, s, backupDir, &manifest); err != nil {
		return "", fmt.Errorf("back up the database: %w", err)
	}

	coverArtDst := filepath.Join(backupDir, "cover_art")
	manifest.CoverArtCount, manifest.CoverArtSizeBytes, err = copyDir(filepath.Join(s.storagePath, "cover_art"), coverArtDst)
	if err != nil {
		return "", fmt.Errorf("copy cover art: %w", err)
	}
	manifest.CoverArtChecksum = "sha256:" + checksumDir(coverArtDst)
	customCoverDst := filepath.Join(backupDir, customcover.DirName)
	manifest.CustomCoverCount, manifest.CustomCoverSizeBytes, err = copyDir(customcover.Dir(s.storagePath), customCoverDst)
	if err != nil {
		return "", fmt.Errorf("copy custom covers: %w", err)
	}
	manifest.CustomCoverChecksum = "sha256:" + checksumDir(customCoverDst)

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal manifest: %w", err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, "manifest.json"), manifestBytes, 0o600); err != nil {
		return "", fmt.Errorf("write manifest: %w", err)
	}

	if err := os.MkdirAll(s.backupPath, 0o750); err != nil {
		return "", fmt.Errorf("create backup path: %w", err)
	}
	archivePath := filepath.Join(s.backupPath, id+".tar.gz")
	if err := createTarGz(archivePath, tmpDir, id); err != nil {
		return "", fmt.Errorf("create archive: %w", err)
	}

	slog.InfoContext(ctx, "backup created", "id", id, "type", backupType, "path", archivePath)
	return id, nil
}

// ListBackups returns all backups sorted by created_at descending.
func (s *Service) ListBackups() ([]BackupInfo, error) {
	pattern := filepath.Join(s.backupPath, "nexorious-backup-*.tar.gz")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("glob backups: %w", err)
	}

	var backups []BackupInfo
	for _, archivePath := range matches {
		manifest, err := readManifestFromArchive(archivePath)
		if err != nil {
			slog.Warn("skipping invalid backup archive", "path", archivePath, logging.KeyErr, err)
			continue
		}
		var sizeBytes int64
		if info, statErr := os.Stat(archivePath); statErr == nil {
			sizeBytes = info.Size()
		}
		bi := BackupInfo{
			ID:         strings.TrimSuffix(filepath.Base(archivePath), ".tar.gz"),
			CreatedAt:  manifest.CreatedAt,
			BackupType: manifest.BackupType,
			SizeBytes:  sizeBytes,
		}
		bi.Stats.Users = manifest.StatsUsers
		bi.Stats.Games = manifest.StatsGames
		bi.Stats.Tags = manifest.StatsTags
		backups = append(backups, bi)
	}

	sort.Slice(backups, func(i, j int) bool {
		return backups[i].CreatedAt.After(backups[j].CreatedAt)
	})

	return backups, nil
}

// newBackupID returns a fresh backup id: the UTC time to the second plus a
// random suffix. Two backups made in the same second (an uploaded archive and
// its pre-restore backup, #1349) must never share an id, because the id names
// the archive file. Nothing parses the id; older archives without the suffix
// stay valid.
func newBackupID() (string, error) {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate backup id: %w", err)
	}
	return fmt.Sprintf("nexorious-backup-%s-%s", time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(b[:])), nil
}

// validateBackupID rejects backup IDs that could escape the backup directory
// via path traversal. A valid ID is a single path component with no separators,
// "..", NUL bytes, or surrounding whitespace.
func validateBackupID(backupID string) error {
	if backupID == "" {
		return apierror.New(apierror.InvalidBackupID).Wrap(fmt.Errorf("%w: empty", ErrInvalidBackupID))
	}
	if strings.ContainsAny(backupID, `/\`) || strings.Contains(backupID, "..") ||
		strings.ContainsRune(backupID, 0) || strings.TrimSpace(backupID) != backupID ||
		filepath.Base(backupID) != backupID {
		return apierror.New(apierror.InvalidBackupID).Wrap(fmt.Errorf("%w: %q", ErrInvalidBackupID, backupID))
	}
	return nil
}

// GetBackupPath returns the full filesystem path for a backup archive after
// validating backupID against path traversal.
func (s *Service) GetBackupPath(backupID string) (string, error) {
	if err := validateBackupID(backupID); err != nil {
		return "", err
	}
	return filepath.Join(s.backupPath, backupID+".tar.gz"), nil
}

// DeleteBackup removes a backup archive file. It is refused with
// ErrOperationInProgress while a backup or restore holds the lock, so the
// backup a restore rolls back to cannot disappear under it.
func (s *Service) DeleteBackup(backupID string) error {
	if !s.mu.TryLock() {
		return ErrOperationInProgress
	}
	defer s.mu.Unlock()
	return s.deleteBackupLocked(backupID)
}

func (s *Service) deleteBackupLocked(backupID string) error {
	path, err := s.GetBackupPath(backupID)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("delete backup %s: %w", backupID, ErrNotFound)
		}
		return fmt.Errorf("delete backup %s: %w", backupID, err)
	}
	slog.Info("backup deleted", "id", backupID)
	return nil
}

// ValidateArchive opens an archive, reads the manifest, checks that every file
// it names is there, and optionally verifies SHA-256 checksums.
func (s *Service) ValidateArchive(archivePath string, verifyChecksums bool, maxMigrationVersion, minMigrationVersion string) (*Manifest, error) {
	manifest, err := readManifestFromArchive(archivePath)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}

	if manifest.Version > MaxManifestVersion {
		return nil, &IncompatibleBackupError{Reason: apierror.New(apierror.BackupUnknownFormat,
			apierror.P("version", manifest.Version), apierror.P("max", MaxManifestVersion))}
	}

	if maxMigrationVersion != "" && manifest.MigrationVersion > maxMigrationVersion {
		return nil, &IncompatibleBackupError{Reason: apierror.New(apierror.BackupFromNewerVersion,
			apierror.P("migration", manifest.MigrationVersion), apierror.P("max", maxMigrationVersion))}
	}

	// Migration floor: a backup older than the v0.17.1 stepping stone cannot be
	// adopted by this binary. Restoring it would replace the database with an
	// un-adoptable schema and strand the instance in the refuse state, so reject
	// it here — before any database mutation. The source must first be upgraded
	// to v0.17.1 (or use export/import).
	if minMigrationVersion != "" && manifest.MigrationVersion < minMigrationVersion {
		return nil, &IncompatibleBackupError{Reason: apierror.New(apierror.BackupTooOld,
			apierror.P("migration", manifest.MigrationVersion), apierror.P("min", minMigrationVersion))}
	}

	if err := manifest.checkTables(); err != nil {
		return nil, err
	}
	missing, err := archiveMissing(archivePath, manifest.files())
	if err != nil {
		return nil, fmt.Errorf("check archive contents: %w", err)
	}
	if missing != "" {
		return nil, fmt.Errorf("archive does not contain %s", missing)
	}

	if verifyChecksums {
		if err := verifyArchiveChecksums(archivePath, manifest); err != nil {
			return nil, fmt.Errorf("checksum verification failed: %w", err)
		}
	}

	return manifest, nil
}

// ArchiveInfo summarizes one candidate backup archive found in the backup
// directory. Files that fail to validate end-to-end (corrupt manifest,
// migration version newer than this binary supports, etc.) are still returned
// with Restorable=false and a human-readable Reason so the UI can show them.
type ArchiveInfo struct {
	Filename   string    `json:"filename"` // base name only
	SizeBytes  int64     `json:"size_bytes"`
	ModTime    time.Time `json:"mtime"`
	Manifest   *Manifest `json:"manifest,omitempty"`
	Restorable bool      `json:"restorable"`
	Reason     string    `json:"reason,omitempty"`
}

// BackupPath returns the configured backup directory path. Exposed so handlers
// can safely resolve a user-supplied filename to a full path under it.
func (s *Service) BackupPath() string {
	return s.backupPath
}

// ListAvailableArchives scans the configured backup directory (top-level only)
// for *.tar.gz files and returns metadata for each. Files appear regardless of
// whether they validate so callers can show non-restorable files with an
// explanation. Sorted newest mtime first.
//
// Returns an empty slice (not an error) when the directory is empty,
// unreadable, or doesn't exist — listing is best-effort discovery.
func (s *Service) ListAvailableArchives(ctx context.Context, maxMigrationVersion, minMigrationVersion string) ([]ArchiveInfo, error) {
	if s.backupPath == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(s.backupPath)
	if err != nil {
		// Missing dir / permission error is not fatal — listing is best-effort.
		slog.DebugContext(ctx, "ListAvailableArchives: ReadDir failed", "path", s.backupPath, logging.KeyErr, err)
		return nil, nil
	}

	infos := make([]ArchiveInfo, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasSuffix(name, ".tar.gz") {
			continue
		}
		fullPath := filepath.Join(s.backupPath, name)
		fi, err := os.Lstat(fullPath)
		if err != nil {
			continue
		}
		// Only regular files. Skip symlinks, sockets, devices.
		if !fi.Mode().IsRegular() {
			continue
		}

		info := ArchiveInfo{
			Filename:  name,
			SizeBytes: fi.Size(),
			ModTime:   fi.ModTime().UTC(),
		}

		manifest, mErr := readManifestFromArchive(fullPath)
		switch {
		case mErr != nil:
			info.Restorable = false
			info.Reason = "unreadable manifest"
		case manifest.Version > MaxManifestVersion:
			info.Restorable = false
			info.Reason = fmt.Sprintf("unknown manifest version %d (max supported: %d)", manifest.Version, MaxManifestVersion)
			info.Manifest = manifest
		case maxMigrationVersion != "" && manifest.MigrationVersion > maxMigrationVersion:
			info.Restorable = false
			info.Reason = fmt.Sprintf(
				"backup was created by a newer version of Nexorious (migration %s); this binary only supports up to migration %s — upgrade before restoring",
				manifest.MigrationVersion, maxMigrationVersion,
			)
			info.Manifest = manifest
		case minMigrationVersion != "" && manifest.MigrationVersion < minMigrationVersion:
			info.Restorable = false
			info.Reason = fmt.Sprintf(
				"backup predates v0.17.1 (migration %s); upgrade the source instance to v0.17.1 before restoring, or use export/import",
				manifest.MigrationVersion,
			)
			info.Manifest = manifest
		default:
			// Final restorability check: the database's files must be present
			// in the archive. Mirrors the assertion ValidateArchive makes at
			// restore time, so a Restorable=true entry is a real promise.
			info.Manifest = manifest
			if manifest.checkTables() != nil {
				info.Reason = "unreadable manifest"
				break
			}
			missing, err := archiveMissing(fullPath, manifest.files())
			switch {
			case err != nil:
				info.Reason = "unreadable archive"
			case missing != "":
				info.Reason = "archive is missing " + missing
			default:
				info.Restorable = true
			}
		}

		infos = append(infos, info)
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].ModTime.After(infos[j].ModTime)
	})
	return infos, nil
}

// archiveMissing returns the first of files the .tar.gz archive does not hold,
// or "" when it holds them all. files are paths inside the archive's one
// top-level directory. It gives up with an error once it has read more than
// maxArchiveEntries entries or decompressed more than maxDecompressedBytes
// before finding them.
func archiveMissing(archivePath string, files []string) (string, error) {
	f, err := os.Open(archivePath) //nolint:gosec // archivePath is an internally-derived backup path, not user input
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer func() { _ = gr.Close() }()
	left := make(map[string]bool, len(files))
	for _, file := range files {
		left[file] = true
	}
	// Skipping an entry's body still decompresses it, so the byte budget is
	// counted on the gzip stream, not on what the walk keeps.
	tr := tar.NewReader(&budgetReader{r: gr, left: maxDecompressedBytes})
	for entries := 1; len(left) > 0; entries++ {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		if entries > maxArchiveEntries {
			return "", fmt.Errorf("archive exceeds maximum of %d entries", maxArchiveEntries)
		}
		if hdr.Typeflag == tar.TypeReg {
			_, inside, _ := strings.Cut(filepath.Clean(hdr.Name), string(filepath.Separator))
			delete(left, inside)
		}
	}
	for _, file := range files {
		if left[file] {
			return file, nil
		}
	}
	return "", nil
}

// budgetReader fails once more than left bytes have been read through it.
type budgetReader struct {
	r    io.Reader
	left int64
}

func (b *budgetReader) Read(p []byte) (int, error) {
	if b.left < 0 {
		return 0, fmt.Errorf("archive exceeds maximum decompressed size of %d bytes", maxDecompressedBytes)
	}
	// Read at most one byte past the budget, which is enough to know it is spent.
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}
	n, err := b.r.Read(p)
	b.left -= int64(n)
	return n, err
}

// --- Helper functions ---

func checksumFile(path string) (string, int64) {
	f, err := os.Open(path) //nolint:gosec // path is an internally-derived backup file path, not user input
	if err != nil {
		return "", 0
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	size, _ := io.Copy(h, f) //nolint:errcheck // hashing a file; hash.Hash.Write never errors
	return hex.EncodeToString(h.Sum(nil)), size
}

func checksumDir(dir string) string {
	h := sha256.New()
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error { //nolint:errcheck // best-effort directory checksum; non-fatal
		if err != nil || d.IsDir() {
			return err
		}
		f, err := os.Open(path) //nolint:gosec // path comes from WalkDir over an internal backup dir, not user input
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		_, _ = io.Copy(h, f) //nolint:errcheck // hash.Hash.Write never returns an error
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

// copyDir copies the regular files and directories under src to dst and
// reports how many files and bytes it copied. Anything else is skipped: a
// symbolic link would bring a file from outside src into the backup.
func copyDir(src, dst string) (fileCount int, totalSize int64, err error) {
	if err := os.MkdirAll(dst, 0o750); err != nil {
		return 0, 0, err
	}
	if _, err := os.Stat(src); os.IsNotExist(err) {
		return 0, 0, nil
	}
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relPath, _ := filepath.Rel(src, path) //nolint:errcheck // path is always under src; cannot fail here
		dstPath := filepath.Join(dst, relPath)
		if d.IsDir() {
			return os.MkdirAll(dstPath, 0o750)
		}
		if !d.Type().IsRegular() {
			if path == src {
				return fmt.Errorf("%s is not a directory", src)
			}
			return nil
		}
		data, err := os.ReadFile(path) //nolint:gosec // path comes from WalkDir over an internal source dir, not user input
		if err != nil {
			return err
		}
		fileCount++
		totalSize += int64(len(data))
		return os.WriteFile(dstPath, data, 0o600) //nolint:gosec // dstPath is filepath.Join(dst, relPath) from WalkDir over an internal dir, not user input
	})
	return fileCount, totalSize, err
}

// writeTarFile writes the regular file at srcPath into tw under the given
// archive name (tarName).
func writeTarFile(tw *tar.Writer, srcPath, tarName string) error {
	info, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	header.Name = tarName
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	file, err := os.Open(srcPath) //nolint:gosec // srcPath is an internally-derived staged backup file, not user input
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	_, err = io.Copy(tw, file)
	return err
}

func createTarGz(archivePath, baseDir, dirName string) error {
	// O_EXCL: never overwrite an existing backup (#1349).
	f, err := os.OpenFile(archivePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // archivePath is an internally-derived backup destination under s.backupPath, not user input
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)

	srcDir := filepath.Join(baseDir, dirName)

	// Write manifest.json first so it is the leading entry in the (non-seekable)
	// gzip stream. readManifestFromArchive reads only the first entry, so
	// listing a backup decompresses only the tiny manifest instead of
	// advancing past the data and cover art. See #983.
	manifestPath := filepath.Join(srcDir, "manifest.json")
	if err := writeTarFile(tw, manifestPath, filepath.Join(dirName, "manifest.json")); err != nil {
		return err
	}

	if err := filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == manifestPath {
			return nil // already written first; don't duplicate it
		}
		relPath, _ := filepath.Rel(baseDir, path) //nolint:errcheck // path is always under baseDir; cannot fail here
		info, err := d.Info()
		if err != nil {
			return err
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = relPath
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		file, err := os.Open(path) //nolint:gosec // path comes from WalkDir over an internal source dir, not user input
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		_, err = io.Copy(tw, file)
		return err
	}); err != nil {
		return err
	}

	if err := tw.Close(); err != nil {
		return err
	}
	return gw.Close()
}

// readManifestFromArchive reads the manifest from the archive's first entry,
// where createTarGz writes it (since v0.14.0; older backups are below the
// restore floor). Nothing past that entry is read, and a manifest over
// maxManifestBytes is refused after reading at most one byte more than that,
// whatever size its tar header claims.
func readManifestFromArchive(archivePath string) (*Manifest, error) {
	f, err := os.Open(archivePath) //nolint:gosec // archivePath is from an internal backup-dir listing or validated by GetBackupPath, not user input
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer func() { _ = gr.Close() }()
	tr := tar.NewReader(gr)
	hdr, err := tr.Next()
	if errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("empty archive")
	}
	if err != nil {
		return nil, err
	}
	if filepath.Base(hdr.Name) != "manifest.json" {
		return nil, fmt.Errorf("first archive entry is %q, not manifest.json", hdr.Name)
	}
	data, err := io.ReadAll(io.LimitReader(tr, maxManifestBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	if len(data) > maxManifestBytes {
		return nil, errManifestTooLarge
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	return &m, nil
}

func verifyArchiveChecksums(archivePath string, manifest *Manifest) error {
	tmpDir, err := os.MkdirTemp("", "nexorious-verify-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	if err := ExtractTarGz(archivePath, tmpDir); err != nil {
		return fmt.Errorf("extract for verification: %w", err)
	}
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("empty archive")
	}
	return verifyExtracted(filepath.Join(tmpDir, entries[0].Name()), manifest)
}

// verifyExtracted checks an extracted backup directory against the checksums
// its manifest records.
func verifyExtracted(backupDir string, manifest *Manifest) error {
	if manifest.Version < 2 {
		if err := verifyFile(backupDir, sqlDumpFile, manifest.DatabaseChecksum); err != nil {
			return err
		}
	} else {
		for _, t := range manifest.Tables {
			if err := verifyFile(backupDir, t.File, t.Checksum); err != nil {
				return err
			}
		}
		// A file the manifest does not name would be left out without a word.
		files, err := os.ReadDir(filepath.Join(backupDir, dataDir))
		if err != nil {
			return err
		}
		if len(files) != len(manifest.Tables) {
			return fmt.Errorf("%s holds %d files, the manifest names %d tables", dataDir, len(files), len(manifest.Tables))
		}
	}
	coverChecksum := checksumDir(filepath.Join(backupDir, "cover_art"))
	expectedCover := strings.TrimPrefix(manifest.CoverArtChecksum, "sha256:")
	if coverChecksum != expectedCover {
		return fmt.Errorf("cover_art checksum mismatch: got %s, expected %s", coverChecksum, expectedCover)
	}
	customCovers := filepath.Join(backupDir, customcover.DirName)
	if manifest.CustomCoverChecksum == "" {
		// A backup from before there were Custom covers.
		if _, err := os.Stat(customCovers); err == nil {
			return fmt.Errorf("the archive holds %s, which the manifest does not name", customcover.DirName)
		}
		return nil
	}
	if got, want := checksumDir(customCovers), strings.TrimPrefix(manifest.CustomCoverChecksum, "sha256:"); got != want {
		return fmt.Errorf("%s checksum mismatch: got %s, expected %s", customcover.DirName, got, want)
	}
	return nil
}

func verifyFile(backupDir, file, checksum string) error {
	got, _ := checksumFile(filepath.Join(backupDir, file))
	if want := strings.TrimPrefix(checksum, "sha256:"); got != want {
		return fmt.Errorf("%s checksum mismatch: got %s, expected %s", file, got, want)
	}
	return nil
}

// maxDecompressedBytes caps the total uncompressed size ExtractTarGz will write
// and archiveMissing will read, guarding against decompression-bomb
// archives whose small compressed form expands to exhaust disk or time. It is a
// var so tests can lower it.
var maxDecompressedBytes int64 = 20 << 30 // 20 GiB

// maxManifestBytes caps the size of a backup's manifest.json. A real one is
// some ten kilobytes.
const maxManifestBytes = 1 << 20 // 1 MiB

var errManifestTooLarge = errors.New("manifest.json exceeds maximum size of 1 MiB")

// maxArchiveEntries caps the number of entries ExtractTarGz and
// archiveMissing will read. Empty files and directories write no bytes, so maxDecompressedBytes does not stop
// an archive of millions of them. It is a var so tests can lower it.
var maxArchiveEntries = 500_000

// ExtractTarGz extracts a .tar.gz archive to destDir. It rejects entries whose
// path would escape destDir and aborts if the total decompressed size exceeds
// maxDecompressedBytes or the archive holds more than maxArchiveEntries entries.
func ExtractTarGz(archivePath, destDir string) error {
	f, err := os.Open(archivePath) //nolint:gosec // archivePath is validated against traversal by GetBackupPath / the setup handler, or is an internal temp file
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gr.Close() }()
	tr := tar.NewReader(gr)
	var totalWritten int64
	var entries int
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		entries++
		if entries > maxArchiveEntries {
			return fmt.Errorf("archive exceeds maximum of %d entries", maxArchiveEntries)
		}
		target := filepath.Join(destDir, hdr.Name) //nolint:gosec // guarded immediately below: rejected unless the cleaned target stays within destDir
		cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) {
			return fmt.Errorf("invalid tar path: %s", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o750); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
				return err
			}
			outFile, err := os.Create(target) //nolint:gosec // target validated against destDir above
			if err != nil {
				return err
			}
			// Bound the copy to the remaining budget (+1 to detect overflow),
			// so a decompression bomb cannot write past maxDecompressedBytes.
			n, err := io.Copy(outFile, io.LimitReader(tr, maxDecompressedBytes-totalWritten+1))
			totalWritten += n
			if err != nil {
				_ = outFile.Close()
				return err
			}
			if err := outFile.Close(); err != nil {
				return err
			}
			if totalWritten > maxDecompressedBytes {
				return fmt.Errorf("archive exceeds maximum decompressed size of %d bytes", maxDecompressedBytes)
			}
		}
	}
}

// moveNoReplace moves src to dst, refusing to overwrite an existing dst.
// A rename across filesystems (the upload staging dir is often on another one)
// falls back to an exclusive copy.
func moveNoReplace(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("%s: %w", dst, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		slog.Warn("remove staged upload after copy", "path", src, logging.KeyErr, err)
	}
	return nil
}

// copyFile copies src to a new file dst. It never overwrites: an existing dst
// is an error. A partially written dst is removed.
func copyFile(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // src is an internally-staged upload path, not user input
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // dst is an internally-derived path under the backup dir, not user input
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

// CheckBackupPath checks that a backup can be written to BACKUP_PATH: it
// creates the directory if missing, then creates and deletes a file in it. A
// migration run checks this on every run, also with nothing to migrate, so a
// path the pre-migration backup could not use shows before a release needs
// it (#1997). It takes no lock: it touches only a file of its own. The error
// names the path.
func (s *Service) CheckBackupPath() error {
	if err := s.writeCheck(); err != nil {
		return fmt.Errorf("BACKUP_PATH %s is not writable: %w", s.backupPath, err)
	}
	return nil
}

// writeCheck is CheckBackupPath's work, its errors unwrapped.
func (s *Service) writeCheck() error {
	if err := os.MkdirAll(s.backupPath, 0o750); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.backupPath, ".nexorious-write-check-*")
	if err != nil {
		return err
	}
	closeErr := f.Close()
	if err := os.Remove(f.Name()); err != nil {
		return fmt.Errorf("delete the check file: %w", err)
	}
	return closeErr
}
