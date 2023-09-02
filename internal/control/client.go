package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.octolab.org/tact/reminders/internal/assistant"
	"go.octolab.org/tact/reminders/internal/core"
)

const DefaultURL = "http://reminders.localhost:17843"

type Client struct {
	base string
	http *http.Client
}

type HTTPError struct {
	Status  int
	Message string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.Status, e.Message) }

func New(base string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || u.Port() == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("--url must be a local HTTP service address with a port")
	}
	host := strings.ToLower(u.Hostname())
	if host != "localhost" && host != "reminders.localhost" && !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("--url needs a loopback address")
	}
	d := net.Dialer{Timeout: 4 * time.Second}
	t := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		h, p, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(h, "reminders.localhost") {
			h = "localhost"
		}
		return d.DialContext(ctx, network, net.JoinHostPort(h, p))
	}, IdleConnTimeout: time.Minute}
	return &Client{base: strings.TrimSuffix(base, "/"), http: &http.Client{Transport: t, Timeout: 30 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) request(ctx context.Context, method, path string, data any, rev string, result any) error {
	var body io.Reader
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if rev != "" {
		req.Header.Set("If-Match", strconv.Quote(rev))
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var msg struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&msg) != nil || msg.Error == "" {
			msg.Error = res.Status
		}
		return &HTTPError{res.StatusCode, msg.Error}
	}
	if result != nil {
		if err := json.NewDecoder(res.Body).Decode(result); err != nil {
			return fmt.Errorf("%s %s succeeded but response could not be decoded: %w", method, path, err)
		}
	}
	return nil
}

func (c *Client) List(ctx context.Context, view string) (core.List, error) {
	var l core.List
	err := c.request(ctx, "GET", "/api/reminders?view="+url.QueryEscape(view), nil, "", &l)
	return l, err
}

func (c *Client) Notifications(ctx context.Context) (core.List, error) {
	var l core.List
	err := c.request(ctx, "GET", "/api/notifications", nil, "", &l)
	return l, err
}

func (c *Client) Get(ctx context.Context, id string) (core.Item, error) {
	var r core.Item
	if !core.ValidID(id) {
		return r, errors.New("id must be a UUID")
	}
	err := c.request(ctx, "GET", "/api/reminders/"+id, nil, "", &r)
	return r, err
}

func (c *Client) Create(ctx context.Context, p core.Patch) (core.Item, error) {
	var r core.Item
	err := c.request(ctx, "POST", "/api/reminders", p, "", &r)
	return r, err
}

func (c *Client) Update(ctx context.Context, id, rev string, p core.Patch) (core.Item, error) {
	var r core.Item
	if !core.ValidID(id) {
		return r, errors.New("id must be a UUID")
	}
	err := c.request(ctx, "PATCH", "/api/reminders/"+id, p, rev, &r)
	return r, err
}

func (c *Client) Delete(ctx context.Context, id, rev string) error {
	if !core.ValidID(id) {
		return errors.New("id must be a UUID")
	}
	return c.request(ctx, "DELETE", "/api/reminders/"+id, nil, rev, nil)
}

// Screen resolves the view and selection shared by one open dashboard tab.
func (c *Client) Screen(ctx context.Context, tab string) (assistant.Snapshot, error) {
	var snapshot assistant.Snapshot
	if !core.ValidID(tab) {
		return snapshot, errors.New("tab must be the UUID shared from Ask Tact")
	}
	err := c.request(ctx, "GET", "/api/agent/screens/"+tab, nil, "", &snapshot)
	return snapshot, err
}
