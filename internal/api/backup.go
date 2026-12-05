package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/backup"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/logging"
)

// BackupHandler handles admin backup endpoints.
type BackupHandler struct {
	svc *backup.Service
	db  *bun.DB
}

// NewBackupHandler returns a new BackupHandler.
func NewBackupHandler(svc *backup.Service, db *bun.DB) *BackupHandler {
	return &BackupHandler{svc: svc, db: db}
}

// parseCronToSchedule converts a stored schedule_cron into the frontend-friendly
// (schedule, scheduleTime, scheduleDay) triple.
//
//	""              → ("manual", "00:00", 0)
//	"MM HH * * *"   → ("daily",  "HH:MM", 0)
//	"MM HH * * D"   → ("weekly", "HH:MM", (D+6)%7)  — frontend 0=Mon, cron 0=Sun
func parseCronToSchedule(cron string) (schedule, scheduleTime string, scheduleDay int) {
	scheduleTime = "00:00"
	if cron == "" {
		return "manual", scheduleTime, 0
	}
	parts := strings.Fields(cron)
	if len(parts) != 5 {
		return "manual", scheduleTime, 0
	}
	h, _ := strconv.Atoi(parts[1]) //nolint:errcheck // malformed cron field defaults to 0
	m, _ := strconv.Atoi(parts[0]) //nolint:errcheck // malformed cron field defaults to 0
	scheduleTime = fmt.Sprintf("%02d:%02d", h, m)
	if parts[4] == "*" {
		return "daily", scheduleTime, 0
	}
	cronDay, _ := strconv.Atoi(parts[4]) //nolint:errcheck // malformed cron field defaults to 0
	return "weekly", scheduleTime, (cronDay + 6) % 7
}

// The largest backup archive a restore accepts as an upload, and how its
// refusal names that size.
const (
	maxRestoreUpload      = 2 << 30
	maxRestoreUploadLabel = "2GB"
)

// buildCronFromSchedule converts the frontend-friendly schedule/time/day into a cron expression.
func buildCronFromSchedule(schedule, scheduleTime string, scheduleDay int) (string, error) {
	if schedule == "manual" {
		return "", nil
	}
	timeParts := strings.SplitN(scheduleTime, ":", 2)
	if len(timeParts) != 2 {
		return "", apierror.New(apierror.ScheduleTimeMalformed, apierror.P("time", strconv.Quote(scheduleTime)))
	}
	hour, err1 := strconv.Atoi(timeParts[0])
	minute, err2 := strconv.Atoi(timeParts[1])
	if err1 != nil || err2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return "", apierror.New(apierror.ScheduleTimeOutOfRange, apierror.P("time", strconv.Quote(scheduleTime)))
	}
	if schedule == "daily" {
		return fmt.Sprintf("%d %d * * *", minute, hour), nil
	}
	if schedule == "weekly" {
		if scheduleDay < 0 || scheduleDay > 6 {
			return "", fmt.Errorf("schedule_day must be 0–6")
		}
		return fmt.Sprintf("%d %d * * %d", minute, hour, (scheduleDay+1)%7), nil
	}
	return "", fmt.Errorf("unknown schedule: %q", schedule)
}

// HandleGetConfig returns the backup configuration (GET /api/admin/backups/config).
func (h *BackupHandler) HandleGetConfig(c *echo.Context) error {
	var cfg models.BackupConfig
	err := h.db.NewSelect().Model(&cfg).Where("id = 1").Scan(c.Request().Context())
	if err != nil {
		logDBError(c.Request().Context(), "backup: load config failed", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load backup config"})
	}
	schedule, scheduleTime, scheduleDay := parseCronToSchedule(cfg.ScheduleCron)
	return c.JSON(http.StatusOK, map[string]any{
		"schedule":        schedule,
		"schedule_time":   scheduleTime,
		"schedule_day":    scheduleDay,
		"retention_mode":  cfg.RetentionMode,
		"retention_value": cfg.RetentionValue,
		"updated_at":      cfg.UpdatedAt,
	})
}

// HandleUpdateConfig updates backup config (PUT /api/admin/backups/config).
func (h *BackupHandler) HandleUpdateConfig(c *echo.Context) error {
	var req struct {
		Schedule       string `json:"schedule"`
		ScheduleTime   string `json:"schedule_time"`
		ScheduleDay    int    `json:"schedule_day"`
		RetentionMode  string `json:"retention_mode"`
		RetentionValue int    `json:"retention_value"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody).InErrorField()
	}
	if req.Schedule != "manual" && req.Schedule != "daily" && req.Schedule != "weekly" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "schedule must be 'manual', 'daily', or 'weekly'"})
	}
	if req.RetentionMode != "days" && req.RetentionMode != "count" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "retention_mode must be 'days' or 'count'"})
	}
	if req.RetentionValue < 1 {
		return apierror.New(apierror.RetentionValueTooSmall).InErrorField()
	}

	cron, err := buildCronFromSchedule(req.Schedule, req.ScheduleTime, req.ScheduleDay)
	if coded := codedError(err); coded != nil {
		return coded.InErrorField()
	}
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	// Under the service lock, so the schedule does not change during a restore.
	err = h.svc.Exclusive(func() error {
		_, err := h.db.NewUpdate().
			TableExpr("backup_config").
			Set("schedule_cron = ?", cron).
			Set("retention_mode = ?", req.RetentionMode).
			Set("retention_value = ?", req.RetentionValue).
			Set("updated_at = now()").
			Where("id = 1").
			Exec(context.WithoutCancel(c.Request().Context()))
		return err
	})
	if errors.Is(err, backup.ErrOperationInProgress) {
		return apierror.New(apierror.BackupBusy).InErrorField()
	}
	if err != nil {
		logDBWriteError(c.Request().Context(), "backup: update config failed", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to update backup config"})
	}

	return c.JSON(http.StatusOK, map[string]any{
		"schedule":        req.Schedule,
		"schedule_time":   req.ScheduleTime,
		"schedule_day":    req.ScheduleDay,
		"retention_mode":  req.RetentionMode,
		"retention_value": req.RetentionValue,
		"updated_at":      time.Now().UTC(),
	})
}

// HandleListBackups lists all backups (GET /api/admin/backups).
func (h *BackupHandler) HandleListBackups(c *echo.Context) error {
	backups, err := h.svc.ListBackups()
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "backup: list backups failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to list backups"})
	}
	if backups == nil {
		backups = []backup.BackupInfo{}
	}
	return c.JSON(http.StatusOK, map[string]any{
		"backups": backups,
		"total":   len(backups),
	})
}

// HandleCreateBackup creates a manual backup (POST /api/admin/backups).
func (h *BackupHandler) HandleCreateBackup(c *echo.Context) error {
	id, err := h.svc.CreateBackup(c.Request().Context(), "manual")
	if err != nil {
		if errors.Is(err, backup.ErrOperationInProgress) {
			return apierror.New(apierror.BackupAlreadyRunning).InErrorField()
		}
		if coded := noClientRefusal(err, false); coded != nil {
			return coded.InErrorField()
		}
		slog.ErrorContext(c.Request().Context(), "backup creation failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "backup failed"})
	}

	// Apply retention from config
	var cfg models.BackupConfig
	if err := h.db.NewSelect().Model(&cfg).Where("id = 1").Scan(c.Request().Context()); err == nil {
		if retErr := h.svc.ApplyRetention(cfg.RetentionMode, cfg.RetentionValue); retErr != nil {
			slog.WarnContext(c.Request().Context(), "retention cleanup failed", logging.KeyErr, retErr)
		}
	}

	return c.JSON(http.StatusOK, map[string]any{
		"backup_id": id,
		"message":   "Backup created successfully",
	})
}

// HandleDeleteBackup deletes a backup (DELETE /api/admin/backups/:id).
func (h *BackupHandler) HandleDeleteBackup(c *echo.Context) error {
	id := c.Param("id")
	err := h.svc.DeleteBackup(id)
	if err != nil {
		if errors.Is(err, backup.ErrInvalidBackupID) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid backup id"})
		}
		if errors.Is(err, backup.ErrNotFound) {
			return apierror.New(apierror.BackupNotFound).InErrorField()
		}
		if errors.Is(err, backup.ErrOperationInProgress) {
			return apierror.New(apierror.BackupBusy).InErrorField()
		}
		slog.ErrorContext(c.Request().Context(), "backup: delete failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete backup"})
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleDownloadBackup downloads a backup archive (GET /api/admin/backups/:id/download).
func (h *BackupHandler) HandleDownloadBackup(c *echo.Context) error {
	id := c.Param("id")
	path, err := h.svc.GetBackupPath(id)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid backup id"})
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return apierror.New(apierror.BackupFileNotFound).InErrorField()
	}
	return c.Attachment(path, filepath.Base(path))
}

// HandleRestore restores from an existing backup (POST /api/admin/backups/:id/restore).
func (h *BackupHandler) HandleRestore(c *echo.Context) error {
	if ok, err := h.requireClient(c, restoreStored); !ok {
		return err
	}

	var req struct {
		Confirm bool `json:"confirm"`
	}
	if err := c.Bind(&req); err != nil || !req.Confirm {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "confirm must be true"})
	}

	id := c.Param("id")
	res, err := h.svc.RestoreBackup(id, backup.RestoreOpts{})
	return writeRestoreResponse(c, res, err, restoreStored)
}

// HandleRestoreUpload restores from an uploaded file (POST /api/admin/backups/restore/upload).
func (h *BackupHandler) HandleRestoreUpload(c *echo.Context) error {
	if ok, err := h.requireClient(c, restoreUpload); !ok {
		return err
	}

	file, err := c.FormFile("file")
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "file is required"})
	}
	if file.Size > maxRestoreUpload {
		return apierror.New(apierror.BackupTooLarge, apierror.P("size", maxRestoreUploadLabel)).InErrorField()
	}

	src, err := file.Open()
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "backup: open upload failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to open uploaded file"})
	}
	defer func() { _ = src.Close() }()

	tmp, err := os.CreateTemp("", "nexorious-restore-*.tar.gz")
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "backup: create temp file failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to create temp file"})
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	n, err := tmp.ReadFrom(io.LimitReader(src, maxRestoreUpload+1))
	if err != nil {
		_ = tmp.Close()
		slog.ErrorContext(c.Request().Context(), "backup: save upload failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to save uploaded file"})
	}
	_ = tmp.Close()
	if n > maxRestoreUpload {
		_ = os.Remove(tmpPath)
		return apierror.New(apierror.BackupTooLarge, apierror.P("size", maxRestoreUploadLabel)).InErrorField()
	}

	res, err := h.svc.RestoreFromUpload(tmpPath, backup.RestoreOpts{})
	return writeRestoreResponse(c, res, err, restoreUpload)
}

// requireNoUsers enforces the setup-mode gate: the setup-zone restore handlers
// are unauthenticated, so they may only run while the users table is empty.
// It reports whether the handler may continue. When it returns false the
// refusal has already been written and the caller must return err as-is —
// err is nil when the refusal was written successfully, so callers must branch
// on the bool, never on err. A failed count refuses too (fail closed).
func (h *BackupHandler) requireNoUsers(c *echo.Context) (ok bool, err error) {
	ctx := c.Request().Context()
	count, err := h.db.NewSelect().TableExpr("users").Count(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "setup restore gate: count users", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return false, c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "could not verify that setup is still pending; try again"})
	}
	if count > 0 {
		return false, c.JSON(http.StatusForbidden, map[string]string{"error": "restore during setup is only available when no users exist"})
	}
	return true, nil
}

// requireClient answers a restore before it reads anything when there is no
// usable client for the database server, so an admin does not upload a whole
// archive to hear it. It reports whether the handler may continue, the way
// requireNoUsers does.
func (h *BackupHandler) requireClient(c *echo.Context, source restoreSource) (ok bool, err error) {
	ctx := c.Request().Context()
	_, err = h.svc.Client(ctx)
	if err == nil {
		return true, nil
	}
	if coded := noClientRefusal(err, source.setupZone()); coded != nil {
		return false, coded.InErrorField()
	}
	// A 503 the client can retry, not a server fault: warn, not error.
	warnDBError(ctx, "backup: read the database server's version", err)
	return false, c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "could not read the database server's version; try again"})
}

// noClientRefusal is the coded refusal for err when it says there is no usable
// client for the database server, and nil otherwise. The setup zone is
// unauthenticated: there the refusal names neither the server's version nor
// client directories.
func noClientRefusal(err error, setupZone bool) *apierror.Error {
	var noClient *backup.NoClientError
	switch {
	case !errors.As(err, &noClient):
		return nil
	case setupZone:
		return apierror.New(apierror.PgClientUnavailableSetup)
	default:
		return noClient.Coded()
	}
}

// HandleSetupRestore handles restore during initial setup (POST /api/auth/setup/restore).
func (h *BackupHandler) HandleSetupRestore(c *echo.Context) error {
	if ok, err := h.requireNoUsers(c); !ok {
		return err
	}
	if ok, err := h.requireClient(c, restoreSetupUpload); !ok {
		return err
	}

	file, err := c.FormFile("file")
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "file is required"})
	}
	if file.Size > maxRestoreUpload {
		return apierror.New(apierror.BackupTooLarge, apierror.P("size", maxRestoreUploadLabel)).InErrorField()
	}

	src, err := file.Open()
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "backup: open upload failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to open uploaded file"})
	}
	defer func() { _ = src.Close() }()

	tmp, err := os.CreateTemp("", "nexorious-setup-restore-*.tar.gz")
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "backup: create temp file failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to create temp file"})
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	n, err := tmp.ReadFrom(io.LimitReader(src, maxRestoreUpload+1))
	if err != nil {
		_ = tmp.Close()
		slog.ErrorContext(c.Request().Context(), "backup: save upload failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to save uploaded file"})
	}
	_ = tmp.Close()
	if n > maxRestoreUpload {
		_ = os.Remove(tmpPath)
		return apierror.New(apierror.BackupTooLarge, apierror.P("size", maxRestoreUploadLabel)).InErrorField()
	}

	res, err := h.svc.RestoreFromUpload(tmpPath, backup.RestoreOpts{SetupZone: true})
	return writeRestoreResponse(c, res, err, restoreSetupUpload)
}

// HandleSetupListBackups lists candidate backup archives in the configured
// backup directory during initial setup (GET /api/auth/setup/backups).
func (h *BackupHandler) HandleSetupListBackups(c *echo.Context) error {
	if ok, err := h.requireNoUsers(c); !ok {
		return err
	}

	maxMigration, minMigration := h.svc.MigrationWindow()

	infos, err := h.svc.ListAvailableArchives(c.Request().Context(), maxMigration, minMigration)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "setup list backups failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to list backups"})
	}

	type manifestDTO struct {
		CreatedAt        time.Time `json:"created_at"`
		AppVersion       string    `json:"app_version"`
		MigrationVersion string    `json:"migration_version"`
		BackupType       string    `json:"backup_type"`
		Stats            struct {
			Users int `json:"users"`
			Games int `json:"games"`
			Tags  int `json:"tags"`
		} `json:"stats"`
	}
	type entryDTO struct {
		Filename   string       `json:"filename"`
		SizeBytes  int64        `json:"size_bytes"`
		ModTime    time.Time    `json:"mtime"`
		Restorable bool         `json:"restorable"`
		Reason     string       `json:"reason,omitempty"`
		Manifest   *manifestDTO `json:"manifest,omitempty"`
	}

	out := make([]entryDTO, 0, len(infos))
	for _, info := range infos {
		e := entryDTO{
			Filename:   info.Filename,
			SizeBytes:  info.SizeBytes,
			ModTime:    info.ModTime,
			Restorable: info.Restorable,
			Reason:     info.Reason,
		}
		if info.Manifest != nil {
			m := &manifestDTO{
				CreatedAt:        info.Manifest.CreatedAt,
				AppVersion:       info.Manifest.AppVersion,
				MigrationVersion: info.Manifest.MigrationVersion,
				BackupType:       info.Manifest.BackupType,
			}
			m.Stats.Users = info.Manifest.StatsUsers
			m.Stats.Games = info.Manifest.StatsGames
			m.Stats.Tags = info.Manifest.StatsTags
			e.Manifest = m
		}
		out = append(out, e)
	}

	return c.JSON(http.StatusOK, map[string]any{"backups": out})
}

// HandleSetupRestoreFromDisk restores from a backup that already exists in the
// configured backup directory (POST /api/auth/setup/restore/disk). Body:
//
//	{ "filename": "nexorious-backup-20260520-093015.tar.gz" }
//
// Only top-level regular files inside the configured BACKUP_PATH are
// accepted. Symlinks are rejected. The on-disk file is preserved unchanged —
// it is not renamed, moved, or deleted by the restore operation.
//
// Trust model: BACKUP_PATH must be writable only by the nexorious process.
// Hardlinks at top level are not detected by os.Lstat and would be opened
// like a regular file; the manifest validation that follows bounds disclosure
// to "is this a valid Nexorious archive", not arbitrary read.
func (h *BackupHandler) HandleSetupRestoreFromDisk(c *echo.Context) error {
	if ok, err := h.requireNoUsers(c); !ok {
		return err
	}
	if ok, err := h.requireClient(c, restoreSetupDisk); !ok {
		return err
	}

	var body struct {
		Filename string `json:"filename"`
	}
	if err := c.Bind(&body); err != nil {
		return apierror.New(apierror.InvalidJSONBody).InErrorField()
	}

	filename := body.Filename
	if filename == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "filename is required"})
	}

	// Layered path-traversal defense. None of these checks alone is enough.
	if strings.ContainsAny(filename, `/\`) || strings.Contains(filename, "..") || strings.ContainsRune(filename, 0) || strings.TrimSpace(filename) != filename || filepath.Base(filename) != filename {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid filename"})
	}

	backupDir := h.svc.BackupPath()
	fullPath := filepath.Join(backupDir, filename)
	if filepath.Dir(fullPath) != filepath.Clean(backupDir) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid filename"})
	}

	fi, err := os.Lstat(fullPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return apierror.New(apierror.BackupNotFound).InErrorField()
		}
		slog.ErrorContext(c.Request().Context(), "setup restore-from-disk lstat failed", logging.KeyErr, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to inspect backup file"})
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid filename"})
	}

	res, err := h.svc.RestoreFromArchive(fullPath, backup.RestoreOpts{SetupZone: true})
	return writeRestoreResponse(c, res, err, restoreSetupDisk)
}

// damageDetail is the archive's own description of its damage: what follows
// the damaged-archive sentinel in err, or all of err's text when nothing does.
// The catalogs already say the archive is damaged, so they show this rather
// than the English message.
func damageDetail(err error) string {
	full := err.Error()
	if _, detail, ok := strings.Cut(full, backup.ErrDamagedArchive.Error()+": "); ok {
		return detail
	}
	return full
}

// restoreSource is where the archive a restore request names comes from.
type restoreSource int

const (
	restoreStored      restoreSource = iota // a backup this server took and stored, by id
	restoreUpload                           // an archive uploaded with the admin request
	restoreSetupUpload                      // an archive uploaded in the setup zone
	restoreSetupDisk                        // an operator-placed file named in the setup zone
)

// setupZone reports whether the request came through the unauthenticated
// setup zone.
func (s restoreSource) setupZone() bool {
	return s == restoreSetupUpload || s == restoreSetupDisk
}

// writeRestoreResponse answers a restore request. Every answer carries
// restarting and the id of this process: once restarting is true the server
// restarts after the response, on success and on failure, and a client waits
// until /health reports a different instance id (#1341). An unexpected
// failure answers a fixed message; its cause is only logged. A damaged archive
// is described to an admin, but not in the unauthenticated setup zone.
func writeRestoreResponse(c *echo.Context, res backup.RestoreResult, err error, source restoreSource) error {
	ctx := c.Request().Context()
	setupZone := source.setupZone()
	body := map[string]any{
		"restarting":  res.Restarting,
		"instance_id": instanceID,
	}
	if res.BackupID != "" {
		body["backup_id"] = res.BackupID
	}
	if res.PreRestoreBackupID != "" {
		body["pre_restore_backup_id"] = res.PreRestoreBackupID
	}
	if res.MigrationError != nil {
		slog.ErrorContext(ctx, "restore: migrating the restored database failed", logging.KeyErr, res.MigrationError, logging.Cat(logging.CategoryDB))
		body["migration_error"] = "the restored database could not be migrated; the server offers the migration again when it is back"
	}

	if err == nil {
		body["success"] = true
		if setupZone {
			body["message"] = "Backup restored. The server is restarting; log in with your restored credentials once it is back."
		} else {
			body["message"] = fmt.Sprintf("Restore completed from %s. The server is restarting; log in again once it is back.", res.BackupID)
		}
		return c.JSON(http.StatusOK, body)
	}

	// A refusal the user can act on is coded; the rest answer a fixed English
	// message. An admin is told the archive's own description of the damage.
	status, msg := http.StatusInternalServerError, "restore failed"
	var coded *apierror.Error
	var incompat *backup.IncompatibleBackupError
	var newerDump *backup.NewerDumpError
	noClient := noClientRefusal(err, setupZone)
	switch {
	case errors.Is(err, backup.ErrOperationInProgress):
		coded = apierror.New(apierror.BackupAlreadyRunning)
	case errors.Is(err, backup.ErrInvalidBackupID):
		status, msg = http.StatusBadRequest, "invalid backup id"
	case errors.Is(err, backup.ErrNotFound):
		coded = apierror.New(apierror.BackupNotFound)
	case errors.As(err, &incompat) && incompat.Reason != nil:
		coded = incompat.Reason
	// A damaged archive the caller supplied or chose is the caller's to fix.
	case errors.Is(err, backup.ErrDamagedArchive) && source != restoreStored:
		slog.WarnContext(ctx, "restore refused: the backup archive is damaged", logging.KeyErr, err, logging.Cat(logging.CategoryValidation))
		if setupZone {
			coded = apierror.New(apierror.BackupDamaged)
		} else {
			coded = apierror.New(apierror.BackupDamagedDetail,
				apierror.P("error", err.Error()), apierror.P("detail", damageDetail(err)))
		}
	// A stored backup that no longer verifies is the server's own data gone
	// bad: a 500 and an error log, still named as damaged.
	case errors.Is(err, backup.ErrDamagedArchive):
		slog.ErrorContext(ctx, "restore failed: the stored backup archive is damaged", "backup_id", res.BackupID, logging.KeyErr, err)
		coded = apierror.New(apierror.StoredBackupDamaged)
	case errors.Is(err, backup.ErrSetupNotPending):
		status, msg = http.StatusForbidden, backup.ErrSetupNotPending.Error()
	case errors.Is(err, backup.ErrSetupCheckFailed):
		status, msg = http.StatusServiceUnavailable, "could not verify that setup is still pending; try again"
	case noClient != nil:
		coded = noClient
	// Two major version numbers reveal nothing worth hiding, so the setup zone
	// is told too. The restore has already logged the failed load.
	case errors.As(err, &newerDump):
		coded = newerDump.Coded()
	case errors.Is(err, backup.ErrBackgroundStillRunning):
		coded = apierror.New(apierror.RestoreBackgroundBusy)
	default:
		// The cause can name paths on disk or carry psql output: it goes to the
		// log, never the response.
		slog.ErrorContext(ctx, "restore failed", "backup_id", res.BackupID, logging.KeyErr, err)
	}
	if res.RolledBack {
		body["rolled_back"] = true
	}
	if coded == nil {
		body["error"] = msg
		return c.JSON(status, body)
	}
	maps.Copy(body, coded.InErrorField().Body())
	return c.JSON(coded.StatusCode(), body)
}
