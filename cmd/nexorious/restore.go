package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/backup"
	"github.com/drzero42/nexorious/internal/config"
	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/migrate"
)

// newRestoreCmd returns the `restore` subcommand.
func newRestoreCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restore <archive>",
		Short: "Replace the database with a backup, without a running server",
		Long: "Replace the database and the cover art with those in a backup archive.\n\n" +
			"The database is left at the backup's migration version: the next start\n" +
			"migrates it forward, or the release the backup was taken by runs on it as\n" +
			"it is. That makes this the way back to the previous release after an\n" +
			"upgrade: restore the pre-migration backup with the new release, then\n" +
			"start the previous one.\n\n" +
			"A pre-restore backup is taken into BACKUP_PATH first, unless the database\n" +
			"is empty or an earlier restore left it unfinished.\n\n" +
			"Stop the server before running this. A server that shows the migration\n" +
			"page or a database error page may keep running; restart it afterwards.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadEnvAndConfig(cmd)
			if err != nil {
				return err
			}
			db := openBunDB(cfg.DatabaseURL)
			defer func() { _ = db.Close() }()
			ctx := context.Background()
			if err := waitForDB(ctx, db, 30*time.Second); err != nil {
				return err
			}
			return restoreArchive(ctx, cmd.OutOrStdout(), db, cfg, args[0])
		},
	}
}

// restoreArchive is the restore command once the database answers. It holds the
// migration lock and the ready lock for the whole restore.
func restoreArchive(ctx context.Context, out io.Writer, db *bun.DB, cfg *config.Config, archive string) error {
	v, err := nexdb.ReadServerVersion(ctx, db)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	if !v.Supported() {
		return fmt.Errorf("restore: refused — %s", nexdb.UnsupportedServerMessage(v))
	}
	lock, err := migrate.NewMigrator(db, cfg.DatabaseURL).AcquireRestoreLock(ctx)
	switch {
	case errors.Is(err, migrate.ErrServerReady):
		return fmt.Errorf("restore: refused — %w; stop every server first, or restore from the app", err)
	case errors.Is(err, migrate.ErrRunInProgress):
		return errors.New("restore: refused — a migration run or another restore is working on this database")
	case err != nil:
		return fmt.Errorf("restore: %w", err)
	}
	defer lock.Release(ctx)

	archive, err = filepath.Abs(archive)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	svc := backup.NewService(db, cfg.DatabaseURL, cfg.BackupPath, cfg.StoragePath, version)
	svc.SetMigrationWindow(migrate.LatestMigration(), migrate.MinRestorableMigration)
	svc.SetRestoreHooks(backup.RestoreHooks{
		BeforeReplace: lock.Check,
		DropIdleConns: func() { nexdb.DropIdleConns(db) },
	})
	res, err := svc.RestoreFromArchive(archive, backup.RestoreOpts{})
	if res.PreRestoreBackupID != "" {
		_, _ = fmt.Fprintf(out, "Pre-restore backup: %s\n", filepath.Join(cfg.BackupPath, res.PreRestoreBackupID+".tar.gz"))
	}
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "Restored %s. The database is at migration %s.\n", archive, res.MigrationVersion)
	return nil
}
