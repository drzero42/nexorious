// Package cliauth holds the nexctl flows that run before a stored API key
// exists: the login bootstrap (LoginAndStoreKey, used by `nexctl account login`
// and `nexctl setup`), the setup orchestration (Preflight, ReportSetupResult)
// for `nexctl setup`, and RunMigrateAndWait for `nexctl migrate`.
package cliauth

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/drzero42/nexorious/internal/clicfg"
	"github.com/drzero42/nexorious/internal/cliclient"
)

// DefaultServerURL is the URL assumed when none is provided.
const DefaultServerURL = "http://localhost:8000"

// LoginAndStoreKey logs in with the given credentials, rotates out any key
// already stored under profileName, mints a fresh CLI key with the given scope
// ("read" or "write"), drops the throwaway session, and saves the key to the
// named profile. The current profile only changes when there was none. askCode
// asks for the Authenticator code or Recovery code; it is called only when the
// server wants one.
func LoginAndStoreKey(ctx context.Context, out io.Writer, client *cliclient.Client, cfg *clicfg.Config, profileName, url, username, password, scope string, askCode func() (string, error)) error {
	sessionID, pendingToken, err := client.Login(ctx, username, password)
	if err == nil && pendingToken != "" {
		var code string
		if code, err = askCode(); err != nil {
			return err
		}
		sessionID, err = client.LoginCode(ctx, pendingToken, code)
	}
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}

	// Rotate: revoke a previously stored key for this profile before minting a new one.
	if existing, _ := cfg.ProfileNamed(profileName); existing.KeyID != "" {
		if err := client.RevokeAPIKeyWithCookie(ctx, sessionID, existing.KeyID); err != nil {
			fmt.Fprintf(out, "warning: could not revoke previous key %s: %v\n", existing.KeyID, err)
		}
	}

	keyName := "cli@" + hostname()
	key, keyID, err := client.CreateAPIKey(ctx, sessionID, keyName, scope)
	if err != nil {
		return fmt.Errorf("create API key failed: %w", err)
	}

	// Drop the throwaway session; failure here is non-fatal.
	if err := client.Logout(ctx, sessionID); err != nil {
		fmt.Fprintf(out, "warning: could not close bootstrap session: %v\n", err)
	}

	cfg.StoreProfile(profileName, clicfg.Profile{
		URL:      url,
		Username: username,
		KeyName:  keyName,
		KeyID:    keyID,
		Key:      key,
	})
	if err := clicfg.Save(cfg); err != nil {
		return fmt.Errorf("API key %q (id %s) was created but saving config failed; "+
			"revoke it from the web UI to avoid an orphaned key: %w", keyName, keyID, err)
	}

	fmt.Fprintf(out, "Logged in to %s as %s.\nStored %s-scoped API key %q (%s)", url, username, scope, keyName, maskKey(key))
	if path, err := clicfg.Path(); err == nil {
		fmt.Fprintf(out, " in %s", path)
	}
	fmt.Fprintln(out, ".")
	return nil
}

func hostname() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "unknown-host"
	}
	return h
}

func maskKey(key string) string {
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "…" + key[len(key)-4:]
}
