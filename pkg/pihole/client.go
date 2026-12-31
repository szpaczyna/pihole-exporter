package pihole

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
	userAgent  string
	password   string
	now        func() time.Time

	authMutex sync.Mutex
	sid       string
	noAuth    bool
	validity  time.Duration
	expiry    time.Time
}

type ClientParams struct {
	BaseURL       string
	Password      string
	SkipTLSVerify bool
	UserAgent     string
}

func New(params ClientParams) (*Client, error) {
	u, err := url.Parse(params.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("error parsing base URL: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("base URL %q needs a scheme and a host", params.BaseURL)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	// FTL's embedded web server has crashed on concurrent requests, so all calls share one connection.
	transport.MaxConnsPerHost = 1
	if params.SkipTLSVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}

	return &Client{
		baseURL:    strings.TrimRight(params.BaseURL, "/"),
		httpClient: &http.Client{Transport: transport},
		userAgent:  params.UserAgent,
		password:   params.Password,
		now:        time.Now,
	}, nil
}

type apiError struct {
	Error *struct {
		Key     string  `json:"key"`
		Message string  `json:"message"`
		Hint    *string `json:"hint"`
	} `json:"error"`
	Session *struct {
		Message *string `json:"message"`
	} `json:"session"`
}

// errorMessage extracts a readable reason from an error response body.
func errorMessage(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, 4096))
	var parsed apiError
	if json.Unmarshal(raw, &parsed) == nil {
		switch {
		case parsed.Error != nil:
			msg := parsed.Error.Key + ": " + parsed.Error.Message
			if parsed.Error.Hint != nil && *parsed.Error.Hint != "" {
				msg += " (" + *parsed.Error.Hint + ")"
			}
			return msg
		case parsed.Session != nil && parsed.Session.Message != nil:
			return *parsed.Session.Message
		}
	}
	return strings.TrimSpace(string(raw))
}

func closeBody(resp *http.Response) {
	// Draining lets the transport reuse the single keep-alive connection.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, sid string) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, fmt.Errorf("error building request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if sid != "" {
		req.Header.Set(sidHeader, sid)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error executing %s %s: %w", method, path, err)
	}
	return resp, nil
}

func (c *Client) get(ctx context.Context, path string, dst any) error {
	sid, err := c.session(ctx)
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, http.MethodGet, path, nil, sid)
	if err != nil {
		return err
	}

	if resp.StatusCode == http.StatusUnauthorized {
		closeBody(resp)
		if c.password == "" {
			return fmt.Errorf("%w: GET %s returned 401 and no password is configured", ErrAuth, path)
		}
		c.invalidate(sid)
		if sid, err = c.session(ctx); err != nil {
			return err
		}
		if resp, err = c.do(ctx, http.MethodGet, path, nil, sid); err != nil {
			return err
		}
		if resp.StatusCode == http.StatusUnauthorized {
			closeBody(resp)
			return fmt.Errorf("%w: GET %s returned 401 after re-authentication", ErrAuth, path)
		}
	}
	defer closeBody(resp)

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: unexpected %d status: %s", path, resp.StatusCode, errorMessage(resp.Body))
	}
	c.touch(sid)

	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return fmt.Errorf("error decoding GET %s response: %w", path, err)
	}
	return nil
}

func get[T any](ctx context.Context, c *Client, path string) (*T, error) {
	var result T
	if err := c.get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) Summary(ctx context.Context) (*Summary, error) {
	return get[Summary](ctx, c, "/api/stats/summary")
}

func (c *Client) Blocking(ctx context.Context) (*Blocking, error) {
	return get[Blocking](ctx, c, "/api/dns/blocking")
}

func (c *Client) TopDomains(ctx context.Context, blocked bool) (*TopDomains, error) {
	return get[TopDomains](ctx, c, fmt.Sprintf("/api/stats/top_domains?blocked=%t&count=10", blocked))
}

func (c *Client) TopClients(ctx context.Context, blocked bool) (*TopClients, error) {
	return get[TopClients](ctx, c, fmt.Sprintf("/api/stats/top_clients?blocked=%t&count=10", blocked))
}

func (c *Client) Upstreams(ctx context.Context) (*Upstreams, error) {
	return get[Upstreams](ctx, c, "/api/stats/upstreams")
}

func (c *Client) DHCPLeases(ctx context.Context) (*DHCPLeases, error) {
	return get[DHCPLeases](ctx, c, "/api/dhcp/leases")
}

func (c *Client) NetworkDevices(ctx context.Context) (*NetworkDevices, error) {
	return get[NetworkDevices](ctx, c, "/api/network/devices")
}

func (c *Client) Version(ctx context.Context) (*Version, error) {
	return get[Version](ctx, c, "/api/info/version")
}

func (c *Client) System(ctx context.Context) (*System, error) {
	return get[System](ctx, c, "/api/info/system")
}

func (c *Client) Sensors(ctx context.Context) (*Sensors, error) {
	return get[Sensors](ctx, c, "/api/info/sensors")
}

func (c *Client) Database(ctx context.Context) (*Database, error) {
	return get[Database](ctx, c, "/api/info/database")
}

func (c *Client) FTL(ctx context.Context) (*FTL, error) {
	return get[FTL](ctx, c, "/api/info/ftl")
}

func (c *Client) Metrics(ctx context.Context) (*Metrics, error) {
	return get[Metrics](ctx, c, "/api/info/metrics")
}

func (c *Client) MessagesCount(ctx context.Context) (*MessagesCount, error) {
	return get[MessagesCount](ctx, c, "/api/info/messages/count")
}

func (c *Client) Groups(ctx context.Context) (*Groups, error) {
	return get[Groups](ctx, c, "/api/groups")
}

func (c *Client) Lists(ctx context.Context) (*Lists, error) {
	return get[Lists](ctx, c, "/api/lists")
}

func (c *Client) AllowedDomains(ctx context.Context) (*Domains, error) {
	return get[Domains](ctx, c, "/api/domains/allow")
}

func (c *Client) DeniedDomains(ctx context.Context) (*Domains, error) {
	return get[Domains](ctx, c, "/api/domains/deny")
}
