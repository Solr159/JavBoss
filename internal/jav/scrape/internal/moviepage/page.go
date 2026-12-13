// Package moviepage fetches HTML for the AirAV and AVBASE clients.
package moviepage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"javboss/internal/jav/scrape/internal/ratelimit"
	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/util"

	"github.com/PuerkitoBio/goquery"
)

type Client struct {
	http    *http.Client
	limiter *ratelimit.Limiter
}

// NewHTTPClient builds the transport used by both lookups and availability checks.
func NewHTTPClient() *http.Client {
	// The application default uses HTTP/1.1, which both sites can reject.
	client := util.NewHTTPClientWithTransport(15*time.Second, func(t *http.Transport) { t.ForceAttemptHTTP2 = true })
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host || len(via) >= 5 {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return client
}

func New(client *http.Client) *Client {
	if client == nil {
		client = NewHTTPClient()
	}
	return &Client{http: client, limiter: ratelimit.New(time.Second)}
}

func (c *Client) Get(ctx context.Context, target string) (*goquery.Document, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	if err = c.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, metadata.ErrNotFound
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Cf-Mitigated") == "challenge" {
		return nil, fmt.Errorf("fetch %s: unexpected response (%d)", target, resp.StatusCode)
	}
	const limit = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", target, err)
	}
	if len(body) > limit {
		return nil, fmt.Errorf("fetch %s: page too large", target)
	}
	return goquery.NewDocumentFromReader(bytes.NewReader(body))
}
