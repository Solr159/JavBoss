// Package jphoo retrieves movie metadata from JPHoo's public HTML pages.
package jphoo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/jav/scrape/internal/baseurl"
	"javboss/internal/jav/scrape/internal/ratelimit"
	"javboss/internal/jav/scrape/metadata"

	"github.com/PuerkitoBio/goquery"
)

const (
	localePath       = "/zh-TW"
	maxResponseBytes = 4 << 20
	cooldownDuration = 3 * time.Hour
)

// DefaultBaseURL is the official JPHoo origin used without an override.
const DefaultBaseURL = "https://www.jphoo.net"

// ErrRateLimited covers both HTTP 429 and JPHoo's HTTP 200 throttle pages.
var ErrRateLimited = errors.New("jphoo: rate limited")

// ErrCooldown indicates that a request was skipped during an existing cooldown.
var ErrCooldown = errors.New("jphoo: cooldown active")

var workPath = regexp.MustCompile(`^/zh-TW/works/[0-9]+$`)

type JPHooClient struct {
	httpClient    *http.Client
	limiter       *ratelimit.Limiter
	mu            sync.RWMutex
	baseURL       string
	cooldownUntil time.Time
}

// New creates a provider using the supplied non-nil HTTP client.
func New(httpClient *http.Client) *JPHooClient {
	return &JPHooClient{httpClient: httpClient, limiter: ratelimit.New(2 * time.Second)}
}

func (p *JPHooClient) BaseURL() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.baseURL == "" {
		return DefaultBaseURL
	}
	return p.baseURL
}

// SetBaseURL replaces the origin; empty or invalid input restores the default.
func (p *JPHooClient) SetBaseURL(raw string) {
	normalized := baseurl.NormalizeOrDefault(raw)
	p.mu.Lock()
	p.baseURL = normalized
	p.mu.Unlock()
}

func (p *JPHooClient) OriginURL() string { return p.BaseURL() }

// InCooldown reports whether requests are paused after a rate-limit response.
func (p *JPHooClient) InCooldown() bool {
	return p.cooldownError() != nil
}

func (p *JPHooClient) cooldownError() error {
	p.mu.RLock()
	until := p.cooldownUntil
	p.mu.RUnlock()
	if time.Now().Before(until) {
		return fmt.Errorf("%w until %s", ErrCooldown, until.Format(time.RFC3339))
	}
	return nil
}

func (p *JPHooClient) startCooldown() {
	p.mu.Lock()
	until := time.Now().Add(cooldownDuration)
	p.cooldownUntil = until
	p.mu.Unlock()
	logging.Info("jphoo: rate limited, pausing requests until %s", until.Format(time.RFC3339))
}

func (p *JPHooClient) LookupJavByCode(ctx context.Context, code string, releaseUnix ...int64) (*metadata.JavInfo, error) {
	info, _, err := p.lookup(ctx, code, true, releaseUnix...)
	return info, err
}

// LookupMovieURLByCode verifies the detail's identifier before returning its URL.
func (p *JPHooClient) LookupMovieURLByCode(ctx context.Context, code string) (string, error) {
	_, target, err := p.lookup(ctx, code, false)
	return target, err
}

func (p *JPHooClient) lookup(ctx context.Context, code string, includeActors bool, releaseUnix ...int64) (*metadata.JavInfo, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	code = strings.TrimSpace(code)
	if normalizeCode(code) == "" {
		return nil, "", metadata.ErrNotFound
	}
	// Metadata lookups fetch search, Traditional Chinese detail, then English cast.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	base := p.BaseURL()
	searchURL := base + localePath + "/basic-search?" + url.Values{"q": {code}}.Encode()
	doc, err := p.fetch(ctx, searchURL)
	if err != nil {
		return nil, "", err
	}
	// A challenge or changed search page must not be cached as a missing movie.
	if doc.Find(`main form[action="/zh-TW/basic-search"] input[name="q"]`).Length() == 0 {
		return nil, "", fmt.Errorf("jphoo: invalid search page")
	}
	var candidates []string
	seen := make(map[string]bool)
	doc.Find("main a[href]").Each(func(_ int, a *goquery.Selection) {
		path, _ := a.Attr("href")
		if workPath.MatchString(path) && normalizeCode(a.Find("strong").First().Text()) == normalizeCode(code) && !seen[path] {
			seen[path] = true
			candidates = append(candidates, base+path)
		}
	})
	// Bound requests even when the site returns many editions of one code.
	if len(candidates) > 5 {
		candidates = candidates[:5]
	}
	var best *metadata.JavInfo
	var bestURL string
	var selection metadata.ReleaseDateSelection
	for _, target := range candidates {
		detail, err := p.fetch(ctx, target)
		if errors.Is(err, metadata.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		info, err := parseMovie(detail, target, code)
		if errors.Is(err, metadata.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		if selection.Consider(info.ReleaseUnix, releaseUnix...) {
			best, bestURL = info, target
			if selection.Exact() {
				break
			}
		}
	}
	if best == nil {
		return nil, "", metadata.ErrNotFound
	}
	if includeActors {
		best.Actors, err = p.resolveActors(ctx, bestURL, code, len(best.Actors))
		if err != nil {
			return nil, "", err
		}
	} else {
		best.Actors = nil
	}
	return best, bestURL, nil
}

func (p *JPHooClient) fetch(ctx context.Context, target string) (*goquery.Document, error) {
	if err := p.cooldownError(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("jphoo: build request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "zh-TW,zh;q=0.9")
	origin := req.URL.Scheme + "://" + req.URL.Host
	req.Header.Set("Referer", origin+localePath+"/")
	if strings.HasPrefix(req.URL.Path, "/en/") {
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		req.Header.Set("Referer", origin+"/en/")
	}
	if err := p.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	// Another request may have triggered a cooldown while we waited.
	if err := p.cooldownError(); err != nil {
		return nil, err
	}
	logging.Info("jphoo request: %s", target)
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("jphoo: request: %w", err)
	}
	defer resp.Body.Close()
	logging.Info("jphoo response status: %d", resp.StatusCode)
	if resp.StatusCode == http.StatusTooManyRequests {
		p.startCooldown()
		return nil, fmt.Errorf("%w: http %d", ErrRateLimited, resp.StatusCode)
	}
	if resp.Header.Get("cf-mitigated") == "challenge" {
		return nil, fmt.Errorf("jphoo: http %d: cloudflare browser verification required", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, metadata.ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jphoo: http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("jphoo: read page: %w", err)
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("jphoo: page response too large")
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("jphoo: parse html: %w", err)
	}
	// Normal pages also embed throttle messages in their translation scripts.
	title, _, _ := strings.Cut(doc.Find("title").First().Text(), " — ")
	if strings.Contains(doc.Find("main p").Text(), "訪問過於頻繁") ||
		title == "作品暫時無法訪問" || title == "Title temporarily inaccessible" {
		p.startCooldown()
		return nil, ErrRateLimited
	}
	return doc, nil
}

func normalizeCode(code string) string {
	return strings.NewReplacer("-", "", " ", "", "_", "").Replace(strings.ToUpper(strings.TrimSpace(code)))
}
