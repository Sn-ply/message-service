package wsclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// Client delivers real-time payloads to online users via api-gateway's internal
// WebSocket hub. It never talks to a browser directly.
type Client struct {
	baseURL string
	secret  string
	http    *http.Client
}

func New(baseURL, secret string) *Client {
	return &Client{
		baseURL: baseURL,
		secret:  secret,
		http:    &http.Client{Timeout: 5 * time.Second},
	}
}

// Send posts a payload for delivery to userID's WebSocket connection, if any.
// Returns delivered=false (no error) when the user isn't currently connected —
// callers should treat that as a normal, ignorable outcome.
func (c *Client) Send(ctx context.Context, userID uuid.UUID, payload any) (delivered bool, err error) {
	body, err := json.Marshal(map[string]any{
		"user_id": userID.String(),
		"payload": payload,
	})
	if err != nil {
		return false, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/ws/send", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Secret", c.secret)

	resp, err := c.http.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, fmt.Errorf("ws delivery failed: unexpected status %d", resp.StatusCode)
	}
}
