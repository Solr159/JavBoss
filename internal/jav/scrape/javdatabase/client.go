package javdatabase

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/jav/scrape/internal/parseutil"
	"javboss/internal/jav/scrape/internal/ratelimit"
	"javboss/internal/jav/scrape/metadata"
)

// JavDatabaseClient retrieves metadata from javdatabase.
type JavDatabaseClient struct {
	httpClient *http.Client
	limiter    *ratelimit.Limiter
}

var errNoActressLink = errors.New("javdatabase: actress link not found")

const javDatabaseRequestInterval = 500 * time.Millisecond

// LookupActressByCode resolves a solo movie code to its actress profile.
func (p *JavDatabaseClient) LookupActressByCode(ctx context.Context, code string) (*metadata.ActressInfo, error) {
	return p.lookupActressByCode(ctx, code)
}

// LookupJavByCode fetches metadata for a given code.
func (p *JavDatabaseClient) LookupJavByCode(ctx context.Context, code string, releaseUnix ...int64) (*metadata.JavInfo, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, metadata.ErrNotFound
	}

	base := "https://www.javdatabase.com"
	movieURL := fmt.Sprintf("%s/movies/%s/", base, code)

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	doc, status, err := p.fetchJavDatabaseHTML(ctx, movieURL, base)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound || doc == nil {
		return nil, metadata.ErrNotFound
	}

	info := parseJavDatabaseMovieInfo(doc)
	if info == nil {
		return nil, metadata.ErrNotFound
	}
	if info.Code != "" && normalizeJavDatabaseCode(info.Code) != normalizeJavDatabaseCode(code) {
		logging.Info("javdatabase: requested code %s resolved to %s", code, info.Code)
		return nil, metadata.ErrNotFound
	}
	if info.Code == "" {
		info.Code = code
	}
	info.CoverURL = parseJavDatabaseCoverURL(doc, movieURL)
	info.SampleImages = parseutil.ParseSampleImages(doc, movieURL)
	if !metadata.MatchesProviderReleaseDate(info.ReleaseUnix, releaseUnix...) {
		return nil, metadata.ErrNotFound
	}
	return info, nil
}

func (p *JavDatabaseClient) lookupActressByCode(ctx context.Context, code string) (*metadata.ActressInfo, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, metadata.ErrNotFound
	}

	base := "https://www.javdatabase.com"

	movieURL := fmt.Sprintf("%s/movies/%s", base, code)

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	doc, status, err := p.fetchJavDatabaseHTML(ctx, movieURL, base)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound || doc == nil {
		return nil, metadata.ErrNotFound
	}

	actressLink, err := findJavDatabaseActressLink(doc)
	if err != nil {
		if errors.Is(err, errNoActressLink) {
			return nil, metadata.ErrNotFound
		}
		return nil, err
	}
	if actressLink == "" {
		return nil, metadata.ErrNotFound
	}
	actressURL := parseutil.ResolveURL(movieURL, actressLink)
	if actressURL == "" {
		return nil, metadata.ErrNotFound
	}

	actressDoc, status, err := p.fetchJavDatabaseHTML(ctx, actressURL, movieURL)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound || actressDoc == nil {
		return nil, metadata.ErrNotFound
	}

	info := parseJavDatabaseActressInfo(actressDoc)
	if info == nil {
		return nil, metadata.ErrNotFound
	}
	info.ProfileURL = actressURL
	return info, nil
}

// New creates a provider using the supplied non-nil HTTP client.
func New(httpClient *http.Client) *JavDatabaseClient {
	return &JavDatabaseClient{httpClient: httpClient, limiter: ratelimit.New(javDatabaseRequestInterval)}
}
