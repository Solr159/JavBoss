package javdb

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/jav/scrape/internal/htmlutil"
	"javboss/internal/jav/scrape/internal/parseutil"
	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/util"

	"golang.org/x/net/html"
)

func (p *JavDBClient) fetchJavDBDetailByCode(ctx context.Context, code string, releaseUnix ...int64) (*html.Node, string, error) {
	searchURL := javDBSearchURL(p.BaseURL(), code)
	searchDoc, status, err := p.fetchJavDBHTML(ctx, searchURL, p.BaseURL())
	if err != nil {
		return nil, "", err
	}
	if status == http.StatusNotFound || searchDoc == nil {
		return nil, "", metadata.ErrNotFound
	}

	var best *html.Node
	var bestURL string
	var selection metadata.ReleaseDateSelection
	for _, target := range findJavDBSearchResultURLs(searchDoc, code, searchURL) {
		doc, status, err := p.fetchJavDBHTML(ctx, target, searchURL)
		if err != nil {
			return nil, "", err
		}
		if status == http.StatusNotFound || doc == nil {
			if len(releaseUnix) == 0 {
				return nil, "", metadata.ErrNotFound
			}
			continue
		}
		if len(releaseUnix) == 0 {
			return doc, target, nil
		}
		fields := extractJavDBMovieFields(doc)
		if fields.Code != "" && normalizeJavDBCode(fields.Code) != normalizeJavDBCode(code) {
			continue
		}
		if selection.Consider(parseutil.ParseDateUnix(fields.ReleaseDate), releaseUnix...) {
			best, bestURL = doc, target
			if selection.Exact() {
				break
			}
		}
	}
	if best == nil {
		return nil, "", metadata.ErrNotFound
	}
	return best, bestURL, nil
}

func (p *JavDBClient) fetchJavDBHTML(ctx context.Context, targetURL, referer string) (*html.Node, int, error) {
	req, err := buildJavDBRequest(ctx, targetURL, referer)
	if err != nil {
		return nil, 0, err
	}

	logging.Info("javdb request: %s", targetURL)
	resp, err := p.doJavDBRequest(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}

	logging.Info("javdb response status: %s, length: %d bytes", resp.Status, len(body))
	if resp.StatusCode == http.StatusNotFound {
		return nil, resp.StatusCode, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("javdb: http %d", resp.StatusCode)
	}

	doc, err := htmlutil.ParseHTMLDocument(body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("javdb: parse html: %w", err)
	}
	return doc, resp.StatusCode, nil
}

func (p *JavDBClient) doJavDBRequest(req *http.Request) (*http.Response, error) {
	if err := p.limiter.Wait(req.Context()); err != nil {
		return nil, err
	}
	return p.httpClient.Do(req)
}

// NewHTTPClient creates a fresh proxy-aware HTTP client with this site's transport settings.
func NewHTTPClient() *http.Client {
	return util.NewHTTPClientWithTransport(15*time.Second, func(t *http.Transport) {
		t.ForceAttemptHTTP2 = true
		t.TLSClientConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			MaxVersion: tls.VersionTLS13,
			NextProtos: []string{"h2", "http/1.1"},
		}
		t.MaxIdleConns = 200
		t.MaxIdleConnsPerHost = 20
		t.MaxConnsPerHost = 50
	})
}

func buildJavDBRequest(ctx context.Context, targetURL, referer string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", javDBUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Cookie", "over18=1")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	return req, nil
}

// OriginURL identifies the origin used for availability checks.
func (p *JavDBClient) OriginURL() string { return p.BaseURL() }
