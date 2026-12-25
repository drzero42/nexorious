package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/twofactor"
)

var errTwoFactorNotOn = errors.New(apierror.New(apierror.TwoFactorNotOn).Message())

// resetUserTwoFactor turns the user's Two-factor sign-in off and signs them out
// everywhere. It is the testable core of the reset-2fa command.
func resetUserTwoFactor(ctx context.Context, db *bun.DB, username string) error {
	var userID string
	err := db.QueryRowContext(ctx, "SELECT id FROM users WHERE username = ?", username).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return errUserNotFound
	}
	if err != nil {
		return fmt.Errorf("look up user %q: %w", username, err)
	}
	wasOn, err := twofactor.Reset(ctx, db, userID)
	if err != nil {
		return err
	}
	if !wasOn {
		return errTwoFactorNotOn
	}
	return nil
}

// newReset2FACmd returns the `reset-2fa` subcommand. Like reset-password it
// connects directly to the database, never to a running instance.
func newReset2FACmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reset-2fa <username>",
		Short: "Turn off a user's Two-factor sign-in directly in the database",
		Long: "Turn off a user's Two-factor sign-in by connecting directly to the\n" +
			"database, not to a running server. Intended for an admin who lost both the\n" +
			"authenticator app and the Recovery codes but can reach Postgres. Wipes the\n" +
			"user's sessions so every device must log in again; the password stays.",
		Args: cobra.ExactArgs(1),
		RunE: runReset2FA,
	}
}

func runReset2FA(cmd *cobra.Command, args []string) error {
	ctx, db, err := openRecoveryDB(cmd)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	switch err := resetUserTwoFactor(ctx, db, args[0]); {
	case errors.Is(err, errUserNotFound):
		return fmt.Errorf("user %q not found", args[0])
	case err != nil:
		return fmt.Errorf("reset two-factor sign-in: %w", err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Two-factor sign-in turned off for %q. All sessions were revoked.\n", args[0])
	return nil
}
