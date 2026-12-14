package backup

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/drzero42/nexorious/internal/logging"
)

// Backup types, as a manifest records them.
const (
	TypeScheduled = "scheduled"
	TypeManual    = "manual"
	// TypePreRestore is the backup a restore takes before it replaces the
	// database.
	TypePreRestore = "pre_restore"
	// TypePreMigration is the backup a migration run takes before it applies
	// anything (#1833).
	TypePreMigration = "pre_migration"
)

// keptPerSafetyKind is how many backups of each safety kind are kept.
const keptPerSafetyKind = 3

// isSafetyKind reports whether backupType is a backup Nexorious takes before
// a step it cannot undo. Of each such kind the keptPerSafetyKind newest are
// kept, whatever their age, pruned when a new one is taken; the regular
// retention neither deletes nor counts them.
func isSafetyKind(backupType string) bool {
	return backupType == TypePreRestore || backupType == TypePreMigration
}

// CreatePreMigrationBackup takes a pre-migration backup, then prunes the
// older pre-migration backups down to the newest keptPerSafetyKind. It
// returns the backup's ID and archive path. Like CreateBackup it returns
// ErrOperationInProgress while another operation holds the service lock, and
// a *NoClientError without a usable client for the database server. A failed
// prune is logged, not returned: the backup was taken.
func (s *Service) CreatePreMigrationBackup(ctx context.Context) (id, path string, err error) {
	if !s.mu.TryLock() {
		return "", "", ErrOperationInProgress
	}
	defer s.mu.Unlock()
	client, err := s.Client(ctx)
	if err != nil {
		return "", "", fmt.Errorf("pre-migration backup: %w", err)
	}
	id, err = s.createBackupLocked(TypePreMigration, client)
	if err != nil {
		return "", "", fmt.Errorf("pre-migration backup: %w", err)
	}
	s.pruneKindLocked(ctx, TypePreMigration, "")
	path, err = s.GetBackupPath(id)
	if err != nil {
		return "", "", fmt.Errorf("pre-migration backup: %w", err)
	}
	return id, path, nil
}

// pruneKindLocked deletes the backups of the safety kind backupType beyond
// the newest keptPerSafetyKind, except spare (a restore's source archive),
// which is never deleted and not counted. The caller holds the service lock.
// Failures are logged: a prune never fails the backup that started it.
func (s *Service) pruneKindLocked(ctx context.Context, backupType, spare string) {
	backups, err := s.ListBackups()
	if err != nil {
		slog.WarnContext(ctx, "backup: list backups to prune", "type", backupType, logging.KeyErr, err)
		return
	}
	kept := 0
	for _, b := range backups {
		if b.BackupType != backupType || b.ID == spare {
			continue
		}
		kept++
		if kept <= keptPerSafetyKind {
			continue
		}
		if err := s.deleteBackupLocked(b.ID); err != nil {
			slog.WarnContext(ctx, "backup: prune an old backup", "id", b.ID, "type", backupType,
				logging.KeyErr, err)
		}
	}
}

// ApplyRetention deletes the backups the retention policy no longer keeps:
// in "days" mode those older than retentionValue days, in "count" mode all
// but the newest retentionValue. Pre-migration and pre-restore backups are
// left out (isSafetyKind). Like DeleteBackup it is refused with
// ErrOperationInProgress while the lock is held.
func (s *Service) ApplyRetention(retentionMode string, retentionValue int) error {
	if !s.mu.TryLock() {
		return ErrOperationInProgress
	}
	defer s.mu.Unlock()

	backups, err := s.ListBackups()
	if err != nil {
		return err
	}

	switch retentionMode {
	case "days":
		cutoff := time.Now().AddDate(0, 0, -retentionValue)
		for _, b := range backups {
			if !isSafetyKind(b.BackupType) && b.CreatedAt.Before(cutoff) {
				if err := s.deleteBackupLocked(b.ID); err != nil {
					slog.Warn("retention: failed to delete old backup", "id", b.ID, logging.KeyErr, err)
				}
			}
		}
	case "count":
		counted := 0
		for _, b := range backups {
			if isSafetyKind(b.BackupType) {
				continue
			}
			counted++
			if counted > retentionValue {
				if err := s.deleteBackupLocked(b.ID); err != nil {
					slog.Warn("retention: failed to delete excess backup", "id", b.ID, logging.KeyErr, err)
				}
			}
		}
	}

	return nil
}
