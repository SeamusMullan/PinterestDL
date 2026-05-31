package pinterest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

const (
	baseURL = "https://www.pinterest.com"
	// A realistic desktop Chrome UA. Pinterest serves the resource API to
	// browser-like clients only.
	userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)

// RateLimitError is returned when Pinterest answers with HTTP 429.
type RateLimitError struct{ RetryAfter time.Duration }

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limited, retry after %s", e.RetryAfter)
}

// Client is a thin wrapper over net/http that knows how to call Pinterest's
// internal resource API, follow shortlinks, and stream media from the CDN.
// A single Client is safe for concurrent use.
type Client struct {
	http  *http.Client
	jar   *cookiejar.Jar
	scrL  *rate.Limiter // limits calls to pinterest.com
	dlL   *rate.Limiter // limits calls to the i.pinimg CDN
}

// UserAgent returns the browser UA the client identifies with, so external
// tools (e.g. ffmpeg for HLS) can match it.
func UserAgent() string { return userAgent }

// NewClient builds a Client with its own cookie jar.
func NewClient() *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{
		jar: jar,
		http: &http.Client{
			Jar:     jar,
			Timeout: 90 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
	}
}

// SetLimiters installs the token buckets used before every outbound request.
func (c *Client) SetLimiters(scrape, download *rate.Limiter) {
	c.scrL = scrape
	c.dlL = download
}

// SetSessionCookie injects the user's own browser session so private/secret
// boards become visible. It accepts either the bare _pinterest_sess value or a
// full "name=value; name2=value2" cookie string copied from devtools.
func (c *Client) SetSessionCookie(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	u, _ := url.Parse(baseURL)
	var cookies []*http.Cookie
	if strings.Contains(raw, "=") {
		for _, part := range strings.Split(raw, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && kv[0] != "" {
				cookies = append(cookies, &http.Cookie{Name: kv[0], Value: kv[1], Domain: ".pinterest.com", Path: "/"})
			}
		}
	}
	if len(cookies) == 0 {
		cookies = append(cookies, &http.Cookie{Name: "_pinterest_sess", Value: raw, Domain: ".pinterest.com", Path: "/"})
	}
	c.jar.SetCookies(u, cookies)
}

func (c *Client) csrfToken() string {
	u, _ := url.Parse(baseURL)
	for _, ck := range c.jar.Cookies(u) {
		if ck.Name == "csrftoken" {
			return ck.Value
		}
	}
	return ""
}

// ensureCSRF loads the homepage once so Pinterest sets the csrftoken cookie that
// the resource API expects. Failures are non-fatal; GET resources often work
// without it.
func (c *Client) ensureCSRF(ctx context.Context) {
	if c.csrfToken() != "" {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/", nil)
	if err != nil {
		return
	}
	c.setBrowserHeaders(req, "")
	resp, err := c.http.Do(req)
	if err != nil {
		return
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}

func (c *Client) setBrowserHeaders(req *http.Request, referer string) {
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
}

// resource performs GET /resource/<name>/get/ with the given options map and
// returns the raw JSON body.
func (c *Client) resource(ctx context.Context, name, sourceURL string, options map[string]any) ([]byte, error) {
	if c.scrL != nil {
		if err := c.scrL.Wait(ctx); err != nil {
			return nil, err
		}
	}
	c.ensureCSRF(ctx)

	payload, err := json.Marshal(map[string]any{"options": options, "context": map[string]any{}})
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("source_url", sourceURL)
	q.Set("data", string(payload))
	endpoint := fmt.Sprintf("%s/resource/%s/get/?%s", baseURL, name, q.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	c.setBrowserHeaders(req, baseURL+sourceURL)
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("X-APP-VERSION", "ab1af2c")
	req.Header.Set("X-Pinterest-AppState", "active")
	// Pinterest's WAF rejects resource calls (403 "Invalid Resource Request")
	// unless this header is present. The value is not validated — only its
	// presence — so a constant is fine.
	req.Header.Set("X-Pinterest-PWS-Handler", "www/[username]/[slug].js")
	req.Header.Set("X-Pinterest-Source-Url", sourceURL)
	if t := c.csrfToken(); t != "" {
		req.Header.Set("X-CSRFToken", t)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &RateLimitError{RetryAfter: parseRetryAfter(resp)}
	}
	if resp.StatusCode != http.StatusOK {
		return body, fmt.Errorf("resource %s: HTTP %d", name, resp.StatusCode)
	}
	return body, nil
}

// ResolveShortlink follows a pin.it (or any) redirect chain and returns the
// final URL.
func (c *Client) ResolveShortlink(ctx context.Context, raw string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ensureScheme(raw), nil)
	if err != nil {
		return "", err
	}
	c.setBrowserHeaders(req, "")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.Request != nil && resp.Request.URL != nil {
		return resp.Request.URL.String(), nil
	}
	return raw, nil
}

// Download streams a media URL to w and returns the number of bytes written.
func (c *Client) Download(ctx context.Context, mediaURL string, w io.Writer) (int64, error) {
	if c.dlL != nil {
		if err := c.dlL.Wait(ctx); err != nil {
			return 0, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mediaURL, nil)
	if err != nil {
		return 0, err
	}
	c.setBrowserHeaders(req, baseURL+"/")
	req.Header.Set("Accept", "image/avif,image/webp,image/*,video/*,*/*;q=0.8")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return 0, &RateLimitError{RetryAfter: parseRetryAfter(resp)}
	}
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return 0, fmt.Errorf("download %s: HTTP %d", mediaURL, resp.StatusCode)
	}
	return io.Copy(w, resp.Body)
}

func parseRetryAfter(resp *http.Response) time.Duration {
	if v := resp.Header.Get("Retry-After"); v != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return time.Duration(secs) * time.Second
		}
	}
	return 30 * time.Second
}
