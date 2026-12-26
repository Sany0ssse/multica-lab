package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
)

// ImportLocalModel streams GGUF bytes without allocating a model-sized buffer.
func (c *APIClient) ImportLocalModel(ctx context.Context, name string, src io.Reader, out any) error {
	path := "/api/local-models/import?name=" + url.QueryEscape(name)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, src)
	if err != nil {
		return err
	}
	c.setHeaders(req)
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return newHTTPError(http.MethodPost, path, resp)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}
