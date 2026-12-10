// Package directadmin is a client for the few calls of the DirectAdmin JSON
// API that the provider needs: reading, replacing and deleting the TLS
// certificate of a domain.
package directadmin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNotFound is returned when the domain or its certificate does not exist.
var ErrNotFound = errors.New("not found")

// Client talks to one DirectAdmin server as one user.
type Client struct {
	http     *http.Client
	baseURL  string
	username string
	loginKey string
	agent    string
}

// Config holds what New needs.
type Config struct {
	// URL is the address of the DirectAdmin server, such as https://da.example.com:2222.
	URL      string
	Username string
	// LoginKey is a login key of the user, or the user's password.
	LoginKey  string
	UserAgent string

	// HTTPClient is used when set, for tests.
	HTTPClient *http.Client
}

// New returns a Client for cfg.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("the DirectAdmin URL %q must start with https://", cfg.URL)
	}
	h := cfg.HTTPClient
	if h == nil {
		h = &http.Client{Timeout: time.Minute}
	}
	return &Client{
		http:     h,
		baseURL:  strings.TrimRight(cfg.URL, "/"),
		username: cfg.Username,
		loginKey: cfg.LoginKey,
		agent:    cfg.UserAgent,
	}, nil
}

// CertFiles are the PEM files of a certificate.
type CertFiles struct {
	Cert  string   `json:"cert"`
	Chain []string `json:"chain"`
	Key   string   `json:"key"`
}

// The certificate of a domain has the domain as its id.
func certPath(domain string) string {
	return "/api/domain-tls/domains/" + url.PathEscape(domain) + "/certs/" + url.PathEscape(domain)
}

// GetCertificate returns the certificate files of domain, or ErrNotFound.
func (c *Client) GetCertificate(ctx context.Context, domain string) (*CertFiles, error) {
	var out CertFiles
	if err := c.do(ctx, http.MethodGet, certPath(domain)+"/files", nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PutCertificate replaces the certificate of domain. The certificate is
// saved even when DirectAdmin does not trust it, as with a Cloudflare origin
// certificate, and is taken off automatic (ACME) renewal.
func (c *Client) PutCertificate(ctx context.Context, domain string, files CertFiles) error {
	if files.Chain == nil {
		files.Chain = []string{}
	}
	q := url.Values{"force": {"true"}, "update-acme-skiplist": {"true"}}
	return c.do(ctx, http.MethodPut, certPath(domain)+"/files", q, files, nil)
}

// DeleteCertificate deletes the certificate of domain and puts the domain
// back on automatic (ACME) renewal. A certificate that is gone already is
// no error.
func (c *Client) DeleteCertificate(ctx context.Context, domain string) error {
	q := url.Values{"update-acme-skiplist": {"true"}}
	err := c.do(ctx, http.MethodDelete, certPath(domain), q, nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, in)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.username, c.loginKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.agent != "" {
		req.Header.Set("User-Agent", c.agent)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%s %s: %w", method, path, ErrNotFound)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return apiError(method, path, resp.StatusCode, data)
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s %s: the answer could not be read: %w", method, path, err)
	}
	return nil
}

// apiError turns an error answer, such as {"type":"BAD_REQUEST","message":"..."},
// into an error. The body never holds the certificate or the key.
func apiError(method, path string, status int, data []byte) error {
	var e struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &e)
	msg := strings.TrimSpace(strings.Join([]string{e.Type, e.Message}, " "))
	if msg == "" {
		msg = http.StatusText(status)
	}
	hint := ""
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		hint = " (check the username and login key, and that the login key may use this command)"
	}
	return fmt.Errorf("DirectAdmin %s %s: %d %s%s", method, path, status, msg, hint)
}
