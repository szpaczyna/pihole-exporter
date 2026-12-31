package pihole

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const (
	sidHeader    = "X-FTL-SID"
	reauthMargin = 10 * time.Second
)

var (
	ErrAuth          = errors.New("pi-hole authentication failed")
	ErrSeatsExceeded = errors.New("pi-hole has no free API seats, raise webserver.api.max_sessions or remove stale sessions")
)

type authResponse struct {
	Session *struct {
		Valid    bool    `json:"valid"`
		SID      *string `json:"sid"`
		Validity float64 `json:"validity"`
		Message  *string `json:"message"`
	} `json:"session"`
}

// session returns the SID to send, logging in when there is no usable session.
// An empty SID with a nil error means no header is needed.
func (c *Client) session(ctx context.Context) (string, error) {
	c.authMutex.Lock()
	defer c.authMutex.Unlock()

	if c.password == "" || c.noAuth {
		return "", nil
	}
	if c.sid != "" && c.now().Before(c.expiry.Add(-reauthMargin)) {
		return c.sid, nil
	}
	if c.sid != "" {
		// Release the old session first so a re-login does not hold two API seats.
		_ = c.logoutLocked(ctx)
	}
	return c.loginLocked(ctx)
}

func (c *Client) loginLocked(ctx context.Context) (string, error) {
	body, err := json.Marshal(map[string]string{"password": c.password})
	if err != nil {
		return "", fmt.Errorf("%w: error marshalling body: %w", ErrAuth, err)
	}
	resp, err := c.do(ctx, http.MethodPost, "/api/auth", body, "")
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrAuth, err)
	}
	defer closeBody(resp)

	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return "", fmt.Errorf("%w: %w: %s", ErrAuth, ErrSeatsExceeded, errorMessage(resp.Body))
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("%w: unexpected %d status: %s", ErrAuth, resp.StatusCode, errorMessage(resp.Body))
	}

	var parsed authResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("%w: error decoding response: %w", ErrAuth, err)
	}
	s := parsed.Session
	if s == nil || !s.Valid {
		msg := "session not valid"
		if s != nil && s.Message != nil {
			msg = *s.Message
		}
		return "", fmt.Errorf("%w: %s", ErrAuth, msg)
	}
	if s.SID == nil || *s.SID == "" {
		c.noAuth = true
		return "", nil
	}

	c.sid = *s.SID
	c.validity = time.Duration(s.Validity * float64(time.Second))
	c.expiry = c.now().Add(c.validity)
	return c.sid, nil
}

// invalidate drops the session after a 401, unless another caller already replaced it.
func (c *Client) invalidate(sid string) {
	c.authMutex.Lock()
	defer c.authMutex.Unlock()
	if c.sid == sid {
		c.sid = ""
		c.noAuth = false
	}
}

// touch extends the local expiry because FTL renews a session on every authenticated request.
func (c *Client) touch(sid string) {
	if sid == "" {
		return
	}
	c.authMutex.Lock()
	defer c.authMutex.Unlock()
	if c.sid == sid {
		c.expiry = c.now().Add(c.validity)
	}
}

// Logout deletes the current session on the Pi-hole so it does not occupy an API seat.
func (c *Client) Logout(ctx context.Context) error {
	c.authMutex.Lock()
	defer c.authMutex.Unlock()
	return c.logoutLocked(ctx)
}

func (c *Client) logoutLocked(ctx context.Context) error {
	if c.sid == "" {
		return nil
	}
	sid := c.sid
	c.sid = ""

	resp, err := c.do(ctx, http.MethodDelete, "/api/auth", nil, sid)
	if err != nil {
		return err
	}
	defer closeBody(resp)
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("DELETE /api/auth: unexpected %d status: %s", resp.StatusCode, errorMessage(resp.Body))
	}
	return nil
}
