package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/logging"
)

// coverUploadRoute is where an upload link leads. The request log writes this
// route in place of the URI, which holds the token.
const coverUploadRoute = "/api/cover-uploads/:token"

// coverLinkLifetime is how long an upload link works.
const coverLinkLifetime = 10 * time.Minute

// coverLinkPurpose is what the links are signed for (crypto.Encrypter.Sign).
const coverLinkPurpose = "cover-upload-link"

// coverLinkHandler makes and serves upload links: a link lets its holder set
// the Custom cover of one game, without another sign-in, until it expires. The
// server keeps no record of a link; its token carries what it allows, signed.
type coverLinkHandler struct {
	userGames    *UserGamesHandler
	signer       *crypto.Encrypter
	cookieSecure bool
}

func newCoverLinkHandler(ugh *UserGamesHandler, signer *crypto.Encrypter, cookieSecure bool) *coverLinkHandler {
	return &coverLinkHandler{userGames: ugh, signer: signer, cookieSecure: cookieSecure}
}

// coverLinkClaims is what a token carries.
type coverLinkClaims struct {
	UserID     string `json:"u"`
	UserGameID string `json:"g"`
	Expires    int64  `json:"e"` // Unix seconds
}

func (h *coverLinkHandler) token(claims coverLinkClaims) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	return enc.EncodeToString(payload) + "." + enc.EncodeToString(h.signer.Sign(coverLinkPurpose, payload)), nil
}

// claims returns what a token allows, and false for one the server did not
// make or that has expired.
func (h *coverLinkHandler) claims(token string) (coverLinkClaims, bool) {
	var claims coverLinkClaims
	encPayload, encSig, _ := strings.Cut(token, ".")
	payload, err := base64.RawURLEncoding.DecodeString(encPayload)
	if err != nil {
		return claims, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(encSig)
	if err != nil || !h.signer.Verify(coverLinkPurpose, payload, sig) {
		return claims, false
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return claims, false
	}
	return claims, time.Now().Unix() < claims.Expires
}

type coverLinkResponse struct {
	UploadURL string    `json:"upload_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// HandleCreateCoverLink handles POST /api/user-games/:id/cover/upload-link. The
// link leads to the server as the caller reached it.
func (h *coverLinkHandler) HandleCreateCoverLink(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, id := auth.UserIDFromContext(c), c.Param("id")
	if err := h.userGames.verifyUserGameOwnership(ctx, id, userID); err != nil {
		return h.userGames.ownershipError(c, err)
	}
	expires := time.Now().Add(coverLinkLifetime).UTC().Truncate(time.Second)
	token, err := h.token(coverLinkClaims{UserID: userID, UserGameID: id, Expires: expires.Unix()})
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, coverLinkResponse{
		UploadURL: h.scheme(c.Request()) + "://" + c.Request().Host + strings.Replace(coverUploadRoute, ":token", token, 1),
		ExpiresAt: expires,
	})
}

// scheme is the one the caller used: what the proxy says (the first, when
// several proxies added theirs), else what SESSION_COOKIE_SECURE implies. A
// caller that forges the header only spoils its own link.
func (h *coverLinkHandler) scheme(req *http.Request) string {
	first, _, _ := strings.Cut(req.Header.Get(echo.HeaderXForwardedProto), ",")
	switch proto := strings.ToLower(strings.TrimSpace(first)); {
	case proto == "https" || proto == "http":
		return proto
	case h.cookieSecure:
		return "https"
	default:
		return "http"
	}
}

// HandleUploadCover handles POST /api/cover-uploads/:token: the same multipart
// form as HandleSetCustomCover, with the link's token for a sign-in. The
// answer names only the outcome.
func (h *coverLinkHandler) HandleUploadCover(c *echo.Context) error {
	// All before the body is read, as nobody has signed in.
	claims, ok := h.claims(c.Param("token"))
	if !ok {
		return apierror.New(apierror.CoverLinkInvalid)
	}
	ctx := logging.WithUserID(c.Request().Context(), claims.UserID)
	c.SetRequest(c.Request().WithContext(ctx))
	// A user disabled since the link was made can no longer use it.
	var active bool
	if err := h.userGames.db.NewRaw(`SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND is_active)`, claims.UserID).Scan(ctx, &active); err != nil {
		return dbError(ctx, "cover upload link: find user", err)
	}
	if !active {
		return apierror.New(apierror.CoverLinkInvalid)
	}
	if err := h.userGames.verifyUserGameOwnership(ctx, claims.UserGameID, claims.UserID); err != nil {
		return h.userGames.ownershipError(c, err)
	}
	if err := h.userGames.storeUploadedCover(c, claims.UserID, claims.UserGameID); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "the cover is set"})
}
