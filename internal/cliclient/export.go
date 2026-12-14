package cliclient

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// ExportResult is the envelope returned by POST /api/export/json and /api/export/csv.
type ExportResult struct {
	JobID          string `json:"job_id"`
	Status         string `json:"status"`
	Message        string `json:"message"`
	EstimatedItems int    `json:"estimated_items"`
}

// TriggerExport enqueues an export job for the given format ("json" or "csv").
// It returns an error immediately for any unsupported format string without
// making a network request.
func (c *Client) TriggerExport(ctx context.Context, key, format string) (*ExportResult, error) {
	if format != "json" && format != "csv" {
		return nil, fmt.Errorf("unsupported export format %q", format)
	}
	var out ExportResult
	if err := c.doBearer(ctx, http.MethodPost, "/api/export/"+format, key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// OpenExportDownload opens the completed export file for jobID via
// GET /api/export/:id/download; see openDownload.
func (c *Client) OpenExportDownload(ctx context.Context, key, jobID string) (filename string, body io.ReadCloser, err error) {
	return c.openDownload(ctx, key, "/api/export/"+url.PathEscape(jobID)+"/download")
}
