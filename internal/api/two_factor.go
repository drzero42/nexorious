package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/twofactor"
)

// twoFactorError is the error to answer with for err from internal/twofactor.
// op names the operation in the log. err must not be nil.
func twoFactorError(c *echo.Context, op string, err error) error {
	var blocked *twofactor.BlockedError
	switch {
	case errors.As(err, &blocked):
		return retryLater(c, apierror.TooManyWrongCodes, blocked.Wait)
	case errors.Is(err, twofactor.ErrWrongCode):
		return apierror.New(apierror.TwoFactorCodeIncorrect)
	case errors.Is(err, twofactor.ErrNoPendingLogin):
		return apierror.New(apierror.PendingLoginExpired)
	case errors.Is(err, twofactor.ErrAlreadyOn):
		return apierror.New(apierror.TwoFactorAlreadyOn)
	case errors.Is(err, twofactor.ErrNotOn):
		return apierror.New(apierror.TwoFactorNotOn)
	case errors.Is(err, twofactor.ErrNoSetup):
		return apierror.New(apierror.TwoFactorNoSetup)
	}
	slog.ErrorContext(c.Request().Context(), op, logging.KeyErr, err, logging.Cat(logging.CategoryAuth))
	return apierror.New(apierror.InternalError)
}

type twoFactorStatusResponse struct {
	Enabled bool `json:"enabled"`
}

// HandleTwoFactorStatus handles GET /api/auth/two-factor.
func (h *AuthHandler) HandleTwoFactorStatus(c *echo.Context) error {
	on, err := twofactor.IsOn(c.Request().Context(), h.db, auth.UserIDFromContext(c))
	if err != nil {
		return dbError(c.Request().Context(), "two-factor status", err)
	}
	return c.JSON(http.StatusOK, twoFactorStatusResponse{Enabled: on})
}

type twoFactorSetupRequest struct {
	CurrentPassword string `json:"current_password"`
}

type twoFactorSetupResponse struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
}

// HandleTwoFactorSetup handles POST /api/auth/two-factor/setup: with the
// user's password it answers with a new secret for their authenticator app.
func (h *AuthHandler) HandleTwoFactorSetup(c *echo.Context) error {
	var req twoFactorSetupRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	userID := auth.UserIDFromContext(c)
	if err := h.checkCurrentPassword(c, userID, req.CurrentPassword); err != nil {
		return err
	}
	setup, err := h.tf.StartSetup(c.Request().Context(), userID)
	if err != nil {
		return twoFactorError(c, "two-factor setup", err)
	}
	return c.JSON(http.StatusOK, twoFactorSetupResponse{Secret: setup.Secret, URI: setup.URI})
}

type twoFactorConfirmRequest struct {
	Code string `json:"code"`
	// RevokeAPIKeys also revokes all of the user's API keys, for when someone
	// else may have had access to the account. Off by default.
	RevokeAPIKeys bool `json:"revoke_api_keys"`
}

type recoveryCodesResponse struct {
	RecoveryCodes []string `json:"recovery_codes"` // shown exactly once
}

// HandleTwoFactorConfirm handles POST /api/auth/two-factor/confirm: a valid
// code turns Two-factor sign-in on and signs out the user's other sessions.
func (h *AuthHandler) HandleTwoFactorConfirm(c *echo.Context) error {
	var req twoFactorConfirmRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	userID := auth.UserIDFromContext(c)
	currentHash, _ := c.Get("session_hash").(string)
	codes, err := h.tf.Confirm(c.Request().Context(), userID, req.Code, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewRaw(
			"DELETE FROM user_sessions WHERE user_id = ? AND session_id_hash != ?", userID, currentHash,
		).Exec(ctx); err != nil {
			return fmt.Errorf("sign out other sessions: %w", err)
		}
		if req.RevokeAPIKeys {
			return revokeAllAPIKeys(ctx, tx, userID)
		}
		return nil
	})
	if err != nil {
		return twoFactorError(c, "two-factor confirm", err)
	}
	return c.JSON(http.StatusOK, recoveryCodesResponse{RecoveryCodes: codes})
}

type twoFactorCodeRequest struct {
	CurrentPassword string `json:"current_password"`
	Code            string `json:"code"`
}

// bindBothFactors reads the password and code of a request that needs both,
// checks the password, and returns the code for the operation to check.
func (h *AuthHandler) bindBothFactors(c *echo.Context) (string, error) {
	var req twoFactorCodeRequest
	if err := c.Bind(&req); err != nil {
		return "", apierror.New(apierror.InvalidRequestBody)
	}
	return req.Code, h.checkCurrentPassword(c, auth.UserIDFromContext(c), req.CurrentPassword)
}

// HandleTwoFactorDisable handles POST /api/auth/two-factor/disable.
func (h *AuthHandler) HandleTwoFactorDisable(c *echo.Context) error {
	code, err := h.bindBothFactors(c)
	if err != nil {
		return err
	}
	if err := h.tf.TurnOff(c.Request().Context(), auth.UserIDFromContext(c), code); err != nil {
		return twoFactorError(c, "two-factor disable", err)
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleNewRecoveryCodes handles POST /api/auth/two-factor/recovery-codes: it
// replaces the user's Recovery codes.
func (h *AuthHandler) HandleNewRecoveryCodes(c *echo.Context) error {
	code, err := h.bindBothFactors(c)
	if err != nil {
		return err
	}
	codes, err := h.tf.NewRecoveryCodes(c.Request().Context(), auth.UserIDFromContext(c), code)
	if err != nil {
		return twoFactorError(c, "new recovery codes", err)
	}
	return c.JSON(http.StatusOK, recoveryCodesResponse{RecoveryCodes: codes})
}
