package cliclient

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"
)

// coverUploadTimeout is how long the server lets an upload take to arrive.
const coverUploadTimeout = 10 * time.Minute

func coverPath(id string) string { return "/api/user-games/" + url.PathEscape(id) + "/cover" }

// SetCustomCover uploads an image as the game's Custom cover via
// PUT /api/user-games/:id/cover (multipart field "file", streamed) and returns
// the game.
func (c *Client) SetCustomCover(ctx context.Context, key, id, filename string, image io.Reader) (*UserGame, error) {
	var out UserGame
	if err := c.withTimeout(coverUploadTimeout).doBearerMultipart(ctx, http.MethodPut, coverPath(id), key, filename, image, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RemoveCustomCover takes the game's Custom cover away via
// DELETE /api/user-games/:id/cover and returns the game.
func (c *Client) RemoveCustomCover(ctx context.Context, key, id string) (*UserGame, error) {
	var out UserGame
	if err := c.doBearer(ctx, http.MethodDelete, coverPath(id), key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CoverUploadLink is a link that sets one game's Custom cover without another
// sign-in, until ExpiresAt (RFC 3339).
type CoverUploadLink struct {
	UploadURL string `json:"upload_url"`
	ExpiresAt string `json:"expires_at"`
}

// CreateCoverUploadLink makes one via
// POST /api/user-games/:id/cover/upload-link.
func (c *Client) CreateCoverUploadLink(ctx context.Context, key, id string) (*CoverUploadLink, error) {
	var out CoverUploadLink
	if err := c.doBearer(ctx, http.MethodPost, coverPath(id)+"/upload-link", key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
