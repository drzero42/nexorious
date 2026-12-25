package storefront

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/uptrace/bun"

	steamsvc "github.com/drzero42/nexorious/internal/services/steam"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// SteamClient is the Steam Web API calls connecting resolves a custom URL
// name and verifies a key and id with, the store call the store sign-in is
// verified with, and the library adapter a sync reads
// through. *steamsvc.Client implements it; the server passes one, so every
// Steam sync shares its rate limit.
type SteamClient interface {
	ResolveVanityURL(ctx context.Context, apiKey, name string) (string, error)
	GetPlayerSummaries(ctx context.Context, apiKey, steamID string) (*steamsvc.SteamPlayerSummary, error)
	RenewStoreSession(ctx context.Context, refreshToken string) (string, error)
	Adapter(apiKey, steamID, refreshToken string) storefrontadapter.Adapter
}

// The ways ConnectSteam rejects a sign-in. Nothing is stored after any of them.
var (
	// ErrInvalidSteamID: the input is neither a SteamID64, a Steam profile
	// address nor a custom URL name, or Steam knows no such player or name.
	ErrInvalidSteamID = errors.New("steam: invalid steam id")
	// ErrInvalidSteamAPIKey: the key is not 32 hex digits, or Steam rejects
	// it.
	ErrInvalidSteamAPIKey = errors.New("steam: invalid web api key")
	// ErrSteamPrivateProfile: the profile is not public, so its library
	// cannot be read.
	ErrSteamPrivateProfile = errors.New("steam: profile is not public")
	// ErrSteamRateLimited: Steam answered 429.
	ErrSteamRateLimited = errors.New("steam: rate limited")
	// ErrSteamUnavailable: Steam could not be reached or gave no usable
	// answer.
	ErrSteamUnavailable = errors.New("steam: unavailable")
)

var (
	steamIDPattern     = regexp.MustCompile(`^7656119[0-9]{10}$`)
	steamAPIKeyPattern = regexp.MustCompile(`^[0-9A-Fa-f]{32}$`)
)

// steamCommunityVisibilityPublic is a public profile's
// communityvisibilitystate.
const steamCommunityVisibilityPublic = 3

// ConnectSteam verifies a Steam profile and Web API key against Steam and
// stores them as the user's Steam Connection. It returns the profile's
// display name. A store sign-in already stored is kept when the Steam account
// is the same, and removed when it is not.
//
// The profile is a SteamID64, a steamcommunity.com/profiles/<SteamID64> or
// steamcommunity.com/id/<name> address, or a bare custom URL name. A name is
// resolved to its SteamID64 with Steam, and the Connection stores only the
// SteamID64.
func (c *Connections) ConnectSteam(ctx context.Context, userID, profile, webAPIKey string) (string, error) {
	steamID, name, ok := parseSteamProfile(profile)
	if !ok {
		return "", ErrInvalidSteamID
	}
	if !steamAPIKeyPattern.MatchString(webAPIKey) {
		return "", ErrInvalidSteamAPIKey
	}
	if name != "" {
		resolved, err := c.clients.Steam.ResolveVanityURL(ctx, webAPIKey, name)
		switch {
		case err != nil:
			return "", steamConnectError(err)
		case resolved == "":
			return "", ErrInvalidSteamID
		case !steamIDPattern.MatchString(resolved):
			return "", ErrSteamUnavailable
		}
		steamID = resolved
	}
	summary, err := c.clients.Steam.GetPlayerSummaries(ctx, webAPIKey, steamID)
	switch {
	case err != nil:
		return "", steamConnectError(err)
	case summary == nil:
		return "", ErrInvalidSteamID
	case summary.CommunityVisibilityState != steamCommunityVisibilityPublic:
		return "", ErrSteamPrivateProfile
	}
	creds := SteamCredentials{WebAPIKey: webAPIKey, SteamID: steamID, DisplayName: summary.PersonaName}
	// Steam accepted the sign-in; storing it does not depend on the caller
	// still waiting.
	ctx = context.WithoutCancel(ctx)
	if err := c.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		old, err := c.lockSteam(ctx, tx, userID)
		if err != nil && !errors.Is(err, ErrNotConnected) {
			return err
		}
		if old.SteamID == steamID {
			creds.StoreRefreshToken = old.StoreRefreshToken
		}
		return c.storeIn(ctx, tx, userID, "steam", creds)
	}); err != nil {
		return "", err
	}
	return summary.PersonaName, nil
}

// steamConnectError is the sentinel a failed Steam call while connecting
// gives. Only the sentinels are returned: Steam's errors can carry the request
// URL, and with it the Web API key.
func steamConnectError(err error) error {
	switch {
	case errors.Is(err, steamsvc.ErrRateLimited):
		return ErrSteamRateLimited
	case errors.Is(err, steamsvc.ErrAPIKeyRejected):
		return ErrInvalidSteamAPIKey
	default:
		return ErrSteamUnavailable
	}
}

// parseSteamProfile reads what the user gave as their Steam profile: a
// SteamID64 is returned as steamID, a custom URL name to resolve as name. An
// address is accepted with or without the http(s) scheme, www. and a trailing
// slash, and only for steamcommunity.com's /profiles/<SteamID64> and
// /id/<name> paths. ok is false for anything else.
func parseSteamProfile(profile string) (steamID, name string, ok bool) {
	s := strings.TrimSpace(profile)
	if s == "" {
		return "", "", false
	}
	if !strings.Contains(s, "/") {
		if steamIDPattern.MatchString(s) {
			return s, "", true
		}
		return "", s, true
	}
	if scheme, rest, found := strings.Cut(s, "://"); found {
		if !strings.EqualFold(scheme, "http") && !strings.EqualFold(scheme, "https") {
			return "", "", false
		}
		s = rest
	}
	host, path, _ := strings.Cut(s, "/")
	host = strings.ToLower(host)
	if host != "steamcommunity.com" && host != "www.steamcommunity.com" {
		return "", "", false
	}
	kind, value, _ := strings.Cut(strings.TrimSuffix(path, "/"), "/")
	if value == "" || strings.ContainsAny(value, "/?#") {
		return "", "", false
	}
	switch {
	case kind == "profiles" && steamIDPattern.MatchString(value):
		return value, "", true
	case kind == "id":
		return "", value, true
	}
	return "", "", false
}
