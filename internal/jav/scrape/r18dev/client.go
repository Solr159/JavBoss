// Package r18dev reads English movie metadata from R18.dev.
package r18dev

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/jav/scrape/internal/moviepage"
	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/util"
)

const origin = "https://r18.dev"
const interval = 7 * time.Second

// Availability probes and regular lookups share one in-flight request and cooldown.
type throttle struct {
	busy chan struct{}
	next time.Time
}

var site = &throttle{busy: make(chan struct{}, 1)}

func (l *throttle) acquire(ctx context.Context) error {
	select {
	case l.busy <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}

	if wait := time.Until(l.next); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			<-l.busy
			return ctx.Err()
		}
	}
	return nil
}

type Client struct {
	http  *http.Client
	limit *throttle
}

func New(client *http.Client) *Client {
	if client == nil {
		client = moviepage.NewHTTPClient()
	}
	return &Client{http: client, limit: site}
}

func (*Client) OriginURL() string { return origin }

var dvdID = regexp.MustCompile(`^([A-Z][A-Z0-9]*)-([0-9]+[A-Z]*)$`)

func (c *Client) LookupJavByCode(ctx context.Context, code string, releaseUnix ...int64) (*metadata.JavInfo, error) {
	code = util.NormalizeJavCode(code)
	parts := dvdID.FindStringSubmatch(code)
	if parts == nil {
		return nil, metadata.ErrNotFound
	}
	target := origin + "/videos/vod/movies/detail/-/dvd_id=" + code + "/json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "application/json")
	if err := c.limit.acquire(ctx); err != nil {
		return nil, err
	}
	delay := interval
	defer func() {
		c.limit.next = time.Now().Add(delay)
		<-c.limit.busy
	}()
	logging.Info("r18dev request: %s", target)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("r18dev request: %w", err)
	}
	defer resp.Body.Close()
	logging.Info("r18dev response status: %s", resp.Status)
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, metadata.ErrNotFound
	case http.StatusTooManyRequests:
		delay = max(interval, util.RetryAfter(resp, time.Now(), time.Minute))
		return nil, fmt.Errorf("r18dev: http 429, cooldown %s", delay)
	case http.StatusOK:
	default:
		return nil, fmt.Errorf("r18dev: http %d", resp.StatusCode)
	}
	var data struct {
		ID            string `json:"content_id"`
		Date          string `json:"release_date"`
		Title         string
		Maker, Series struct{ Name string }
		Duration      int `json:"runtime_minutes"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&data); err != nil {
		return nil, fmt.Errorf("r18dev decode: %w", err)
	}
	// Distributor prefixes and padding vary. Keep digits in the DVD prefix (e.g. T28).
	pattern := `(?i)^(?:h_)?[0-9]*` + parts[1] + `0*` + strings.TrimLeft(parts[2], "0") + `$`
	if data.ID == "" {
		return nil, fmt.Errorf("r18dev: missing content_id")
	}
	if !regexp.MustCompile(pattern).MatchString(data.ID) {
		return nil, metadata.ErrNotFound
	}
	date, err := time.Parse(time.DateOnly, data.Date)
	if err != nil {
		return nil, fmt.Errorf("r18dev release date: %w", err)
	}
	if !metadata.MatchesProviderReleaseDate(date.Unix(), releaseUnix...) {
		return nil, metadata.ErrNotFound
	}
	return &metadata.JavInfo{
		Provider:    metadata.ProviderR18Dev,
		Code:        code,
		Title:       strings.TrimSpace(data.Title),
		Studio:      strings.TrimSpace(data.Maker.Name),
		Series:      strings.TrimSpace(data.Series.Name),
		DurationMin: data.Duration,
		ReleaseUnix: date.Unix(),
	}, nil
}
