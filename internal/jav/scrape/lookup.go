package scrape

import (
	"context"
	"fmt"
	"strings"
	"time"

	"javboss/internal/jav/scrape/metadata"
)

type movieCacheKey struct{}

// RefreshMovie bypasses cached lookups during a manual file retry.
func RefreshMovie(ctx context.Context) context.Context {
	return context.WithValue(ctx, movieCacheKey{}, true)
}

// LookupJavByCode queries the default client.
func LookupJavByCode(ctx context.Context, code string, provider Provider) (*JavInfo, error) {
	return defaultMetadataClient.LookupJavByCode(ctx, code, provider)
}

// LookupJavByCodeAndDate matches a known release date within the provider tolerance.
func LookupJavByCodeAndDate(ctx context.Context, code string, provider Provider, releaseUnix int64) (*JavInfo, error) {
	return defaultMetadataClient.LookupJavByCode(ctx, code, provider, releaseUnix)
}

// LookupJavByCode optionally filters results by proximity to a UTC release date.
func (c *MetadataClient) LookupJavByCode(ctx context.Context, code string, provider Provider, releaseUnix ...int64) (*JavInfo, error) {
	return c.lookupJavByCode(ctx, code, provider, "", releaseUnix...)
}

func (c *MetadataClient) lookupJavByCode(ctx context.Context, code string, provider Provider, group codeGroup, releaseUnix ...int64) (movie *JavInfo, lookupErr error) {
	finish := observe(ctx, provider, code, group)
	fromCache := false
	defer func() { finish(movie, lookupErr, fromCache) }()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	implementation, err := c.providerFor(provider)
	if err != nil {
		return nil, err
	}
	lookup, ok := implementation.(MovieLookup)
	if !ok {
		return nil, fmt.Errorf("%s: lookup_jav: %w", provider, ErrUnsupportedOperation)
	}
	codeKey := providerLookupCacheKey(provider, implementation, "lookup_jav", code)
	key := codeKey
	if len(releaseUnix) > 0 {
		if len(releaseUnix) != 1 || releaseUnix[0] <= 0 {
			return nil, ErrNotFound
		}
		key = "release:v2:" + time.Unix(releaseUnix[0], 0).UTC().Format(time.DateOnly) + ":" + codeKey
	}
	refresh, _ := ctx.Value(movieCacheKey{}).(bool)
	if !refresh {
		if cached, ok, err := lookupCacheGet[JavInfo](c, key); ok {
			fromCache = true
			if cached != nil && !metadata.MatchesProviderReleaseDate(cached.ReleaseUnix, releaseUnix...) {
				return nil, ErrNotFound
			}
			return cached, err
		}
		if len(releaseUnix) > 0 {
			// A code-only search may have cached the first of several editions.
			// Only direct detail endpoints can safely reuse an inexact hit.
			matches := metadata.MatchesReleaseDate
			switch provider {
			case ProviderJavMenu, ProviderJavBus, ProviderJavDatabase, ProviderR18Dev:
				matches = metadata.MatchesProviderReleaseDate
			}
			cached, ok, err := lookupCacheGet[JavInfo](c, codeKey)
			if ok && err == nil && cached != nil && matches(cached.ReleaseUnix, releaseUnix...) {
				fromCache = true
				return cached, nil
			}
		}
	}
	result, err := lookup.LookupJavByCode(ctx, code, releaseUnix...)
	if err == nil && result != nil && !metadata.MatchesProviderReleaseDate(result.ReleaseUnix, releaseUnix...) {
		result, err = nil, ErrNotFound
	}
	cacheableLookupResult(c, key, result, err)
	return result, err
}

// LookupActressByCode queries the default client.
func LookupActressByCode(ctx context.Context, code string, provider Provider) (*ActressInfo, error) {
	return defaultMetadataClient.LookupActressByCode(ctx, code, provider)
}

func (c *MetadataClient) LookupActressByCode(ctx context.Context, code string, provider Provider) (*ActressInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	implementation, err := c.providerFor(provider)
	if err != nil {
		return nil, err
	}
	lookup, ok := implementation.(ActressCodeLookup)
	if !ok {
		return nil, fmt.Errorf("%s: lookup_actress_code: %w", provider, ErrUnsupportedOperation)
	}
	key := providerLookupCacheKey(provider, implementation, "lookup_actress_code", code)
	if cached, ok, err := lookupCacheGet[ActressInfo](c, key); ok {
		return cached, err
	}
	result, err := lookup.LookupActressByCode(ctx, code)
	cacheableLookupResult(c, key, result, err)
	return result, err
}

// LookupActressByJapaneseName queries the default client.
func LookupActressByJapaneseName(ctx context.Context, name string, provider Provider) (*ActressInfo, error) {
	return defaultMetadataClient.LookupActressByJapaneseName(ctx, name, provider)
}

func (c *MetadataClient) LookupActressByJapaneseName(ctx context.Context, name string, provider Provider) (*ActressInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	implementation, err := c.providerFor(provider)
	if err != nil {
		return nil, err
	}
	lookup, ok := implementation.(ActressNameLookup)
	if !ok {
		return nil, fmt.Errorf("%s: lookup_actress_name: %w", provider, ErrUnsupportedOperation)
	}
	key := providerLookupCacheKey(provider, implementation, "lookup_actress_name", name)
	if cached, ok, err := lookupCacheGet[ActressInfo](c, key); ok {
		return cached, err
	}
	result, err := lookup.LookupActressByName(ctx, name)
	cacheableLookupResult(c, key, result, err)
	return result, err
}

// LookupActressURLByCodeAndName queries the default client.
func LookupActressURLByCodeAndName(ctx context.Context, code, name string, provider Provider) (string, error) {
	return defaultMetadataClient.LookupActressURLByCodeAndName(ctx, code, name, provider)
}

func (c *MetadataClient) LookupActressURLByCodeAndName(ctx context.Context, code, name string, provider Provider) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	implementation, err := c.providerFor(provider)
	if err != nil {
		return "", err
	}
	lookup, ok := implementation.(ActressURLLookup)
	if !ok {
		return "", fmt.Errorf("%s: lookup_actress_url_code_name: %w", provider, ErrUnsupportedOperation)
	}
	input := strings.ToUpper(strings.TrimSpace(code)) + "|" + strings.Join(strings.Fields(name), " ")
	key := providerLookupCacheKey(provider, implementation, "lookup_actress_url_code_name", input)
	if cached, ok, err := lookupCacheGet[string](c, key); ok {
		if cached == nil {
			return "", err
		}
		return *cached, err
	}
	result, err := lookup.LookupActressURLByCodeAndName(ctx, code, name)
	cacheableLookupResult(c, key, result, err)
	return result, err
}

// LookupSeriesURLByCode queries the default client.
func LookupSeriesURLByCode(ctx context.Context, code string, provider Provider) (string, error) {
	return defaultMetadataClient.LookupSeriesURLByCode(ctx, code, provider)
}

func (c *MetadataClient) LookupSeriesURLByCode(ctx context.Context, code string, provider Provider) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	implementation, err := c.providerFor(provider)
	if err != nil {
		return "", err
	}
	lookup, ok := implementation.(SeriesURLLookup)
	if !ok {
		return "", fmt.Errorf("%s: lookup_series_url: %w", provider, ErrUnsupportedOperation)
	}
	key := providerLookupCacheKey(provider, implementation, "lookup_series_url", code)
	if cached, ok, err := lookupCacheGet[string](c, key); ok {
		if cached == nil {
			return "", err
		}
		return *cached, err
	}
	result, err := lookup.LookupSeriesURLByCode(ctx, code)
	cacheableLookupResult(c, key, result, err)
	return result, err
}

// LookupStudioURLByCode queries the default client.
func LookupStudioURLByCode(ctx context.Context, code string, provider Provider) (string, error) {
	return defaultMetadataClient.LookupStudioURLByCode(ctx, code, provider)
}

func (c *MetadataClient) LookupStudioURLByCode(ctx context.Context, code string, provider Provider) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	implementation, err := c.providerFor(provider)
	if err != nil {
		return "", err
	}
	lookup, ok := implementation.(StudioURLLookup)
	if !ok {
		return "", fmt.Errorf("%s: lookup_studio_url: %w", provider, ErrUnsupportedOperation)
	}
	key := providerLookupCacheKey(provider, implementation, "lookup_studio_url", code)
	if cached, ok, err := lookupCacheGet[string](c, key); ok {
		if cached == nil {
			return "", err
		}
		return *cached, err
	}
	result, err := lookup.LookupStudioURLByCode(ctx, code)
	cacheableLookupResult(c, key, result, err)
	return result, err
}

// LookupMovieURLByCode resolves a provider's movie page. JavDB may return its search page for ambiguous results.
func (c *MetadataClient) LookupMovieURLByCode(ctx context.Context, code string, provider Provider) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	implementation, err := c.providerFor(provider)
	if err != nil {
		return "", err
	}
	lookup, ok := implementation.(MovieURLLookup)
	if !ok {
		return "", fmt.Errorf("%s: movie url: %w", provider, ErrUnsupportedOperation)
	}
	return lookup.LookupMovieURLByCode(ctx, code)
}
func LookupJavDBURLByCode(ctx context.Context, code string) (string, error) {
	return defaultMetadataClient.LookupMovieURLByCode(ctx, code, ProviderJavDB)
}
func LookupAvsoxURLByCode(ctx context.Context, code string) (string, error) {
	return defaultMetadataClient.LookupMovieURLByCode(ctx, code, ProviderAvsox)
}
func FetchJavBusGenreCategories(ctx context.Context) ([]JavBusGenreCategory, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	implementation, err := defaultMetadataClient.providerFor(ProviderJavBus)
	if err != nil {
		return nil, err
	}
	lookup, ok := implementation.(GenreCategoryLookup)
	if !ok {
		return nil, ErrUnsupportedOperation
	}
	return lookup.FetchGenreCategories(ctx)
}
