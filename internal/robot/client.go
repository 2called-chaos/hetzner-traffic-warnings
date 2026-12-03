// Package robot is a small client for the Hetzner Robot Webservice.
//
// It hides the API's wire format and quirks from the rest of the program:
// callers get plain Go values and typed errors.
package robot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// DefaultBaseURL is the Robot Webservice endpoint.
const DefaultBaseURL = "https://robot-ws.your-server.de"

// Client talks to the Robot Webservice using HTTP Basic Auth.
type Client struct {
	BaseURL  string
	User     string
	Password string
	HTTP     *http.Client
}

// APIError is an error response from the Robot Webservice.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	switch {
	case e.Status == http.StatusUnauthorized:
		return "Robot rejected the webservice credentials (HTTP 401). Check the Robot user and password; Robot blocks the source IP for 10 minutes after 3 failed logins"
	case e.Code == "RATE_LIMIT_EXCEEDED":
		return fmt.Sprintf("Robot rate limit exceeded: %s", e.Message)
	case e.Code != "":
		return fmt.Sprintf("Robot API error %d %s: %s", e.Status, e.Code, e.Message)
	default:
		return fmt.Sprintf("Robot API error: HTTP %d", e.Status)
	}
}

// IsNotFound reports whether err is a Robot NOT_FOUND-style error.
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodGet, path, nil, out)
}

func (c *Client) do(ctx context.Context, method, path string, form url.Values, out any) error {
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.User, c.Password)
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("calling Robot %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading Robot response for %s %s: %w", method, path, err)
	}
	if resp.StatusCode >= 300 {
		apiErr := &APIError{Status: resp.StatusCode}
		var wire struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &wire) == nil {
			apiErr.Code = wire.Error.Code
			apiErr.Message = wire.Error.Message
		}
		return apiErr
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding Robot response for %s %s: %w", method, path, err)
	}
	return nil
}
