// Package classifier calls the local NSFW classifier sidecar.
package classifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"time"
)

// Client classifies one processed image and returns a score in [0, 1].
type Client interface {
	// Classify returns the NSFW score for img, or a non-nil error if the
	// classifier is unreachable, times out, or returns a malformed response.
	Classify(ctx context.Context, img []byte) (score float64, err error)
}

// HTTPClient calls a locally hosted classifier sidecar over HTTP.
type HTTPClient struct {
	addr    string
	timeout time.Duration
	http    *http.Client
}

var _ Client = (*HTTPClient)(nil)

// NewHTTPClient returns a client that POSTs images to addr and gives up after timeout.
func NewHTTPClient(addr string, timeout time.Duration) *HTTPClient {
	return &HTTPClient{addr: addr, timeout: timeout, http: &http.Client{Timeout: timeout}}
}

// Classify posts img to the sidecar and returns the score from its JSON reply.
func (c *HTTPClient) Classify(ctx context.Context, img []byte) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.addr, bytes.NewReader(img))
	if err != nil {
		return 0, fmt.Errorf("classifier: %w", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("classifier: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("classifier: status %d", resp.StatusCode)
	}
	var body struct {
		Score *float64 `json:"score"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, fmt.Errorf("classifier: malformed response: %w", err)
	}
	if body.Score == nil {
		return 0, fmt.Errorf("classifier: malformed response: missing score")
	}
	s := *body.Score
	if math.IsNaN(s) || s < 0 || s > 1 {
		return 0, fmt.Errorf("classifier: score %v out of range", s)
	}
	return s, nil
}
