package scrape

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	lookupCacheDefaultKeyVersion = "v1"
	lookupCacheStatusHit         = "hit"
	lookupCacheStatusMiss        = "not_found"

	lookupCacheSuccessTTL  = 90 * 24 * time.Hour
	lookupCacheNotFoundTTL = 7 * 24 * time.Hour
)

var lookupJavCacheKeyVersionByProvider = map[Provider]string{
	ProviderR18Dev:      "v3", // Only metadata from the DVD detail endpoint.
	ProviderFreeJavBT:   "v4", // Parse dates and runtimes with full-width separators.
	ProviderAirAV:       "v4", // Skip stale detail links before caching a miss.
	ProviderJavBus:      "v8", // Use the producer for uncensored studios and the publisher for censored studios.
	ProviderJavDatabase: "v4",
	ProviderJavDB:       "v4",
	ProviderJavDBAPI:    "v6", // Drop the localized title from movie metadata.
	ProviderAvmoo:       "v7", // Resolve relative poster URLs.
	ProviderAvsox:       "v4", // Resolve relative poster URLs.
	ProviderJavMenu:     "v5", // Exclude male cast links.
	ProviderThePornDB:   "v2",
	ProviderJPHoo:       "v3", // Use original actor names from the English work page.
}

var lookupActressNameCacheKeyVersionByProvider = map[Provider]string{
	ProviderMinnanoAV: "v4", // Keep previously invalidated false misses unreadable.
	ProviderAVWiki:    "v5", // Keep previously invalidated false misses unreadable.
}

// LookupCache is a persistent key-value store for provider lookup results.
type LookupCache interface {
	Get(key string, now time.Time) ([]byte, bool, error)
	Set(key string, value []byte, expiresAt time.Time) error
}

type lookupCacheEnvelope struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data,omitempty"`
}

// SetCache configures the default client's lookup cache. Nil disables caching.
func SetCache(store LookupCache) { defaultMetadataClient.SetCache(store) }

// SetCache changes this client's lookup cache safely while lookups are running.
func (c *MetadataClient) SetCache(store LookupCache) {
	c.cacheMu.Lock()
	c.cache = store
	c.cacheMu.Unlock()
}
func (c *MetadataClient) currentLookupCache() LookupCache {
	c.cacheMu.RLock()
	defer c.cacheMu.RUnlock()
	return c.cache
}

func lookupCacheGet[T any](c *MetadataClient, key string) (*T, bool, error) {
	store := c.currentLookupCache()
	if store == nil {
		return nil, false, nil
	}
	raw, ok, err := store.Get(key, time.Now())
	if err != nil || !ok {
		return nil, false, nil
	}
	var envelope lookupCacheEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, false, nil
	}
	switch envelope.Status {
	case lookupCacheStatusMiss:
		return nil, true, ErrNotFound
	case lookupCacheStatusHit:
		if len(envelope.Data) == 0 {
			return nil, false, nil
		}
		var value T
		if err := json.Unmarshal(envelope.Data, &value); err != nil {
			return nil, false, nil
		}
		return &value, true, nil
	default:
		return nil, false, nil
	}
}

func lookupCacheSetHit(c *MetadataClient, key string, value any) {
	if value == nil {
		return
	}
	store := c.currentLookupCache()
	if store == nil {
		return
	}
	data, err := json.Marshal(value)
	if err != nil || string(data) == "null" {
		return
	}
	raw, err := json.Marshal(lookupCacheEnvelope{
		Status: lookupCacheStatusHit,
		Data:   data,
	})
	if err != nil {
		return
	}
	_ = store.Set(key, raw, time.Now().Add(lookupCacheSuccessTTL))
}

func lookupCacheSetNotFound(c *MetadataClient, key string) {
	store := c.currentLookupCache()
	if store == nil {
		return
	}
	raw, err := json.Marshal(lookupCacheEnvelope{
		Status: lookupCacheStatusMiss,
	})
	if err != nil {
		return
	}
	_ = store.Set(key, raw, time.Now().Add(lookupCacheNotFoundTTL))
}

func cacheableLookupResult(c *MetadataClient, key string, value any, err error) {
	if err == nil {
		lookupCacheSetHit(c, key, value)
		return
	}
	if errors.Is(err, ErrNotFound) {
		lookupCacheSetNotFound(c, key)
	}
}

// providerLookupCacheKey uses the same provider instance that runs the lookup.
func providerLookupCacheKey(provider Provider, implementation any, method, input string) string {
	return lookupCacheKey(provider, method, input, configuredProviderBaseURL(provider, implementation))
}

func lookupCacheKey(provider Provider, method, input string, discriminator ...string) string {
	parts := []string{
		lookupCacheKeyVersion(provider, method),
		"jav",
		ParseProvider(int(provider)).String(),
		method,
		normalizeLookupCacheInput(method, input),
	}
	if len(discriminator) > 0 && strings.TrimSpace(discriminator[0]) != "" {
		parts = append(parts, discriminator[0])
	}
	return strings.Join(parts, ":")
}

func lookupCacheKeyVersion(provider Provider, method string) string {
	provider = ParseProvider(int(provider))
	if provider == ProviderJavDBAPI {
		switch method {
		case "lookup_actress_url_code_name", "lookup_series_url", "lookup_studio_url":
			return "v2" // These links also depend on strict movie-number matching.
		}
	}
	if provider == ProviderJavDB && method == "lookup_actress_url_code_name" {
		return "v3"
	}
	if provider == ProviderJavDatabase && method == "lookup_actress_code" {
		return "v2"
	}
	if method == "lookup_jav" {
		if version, ok := lookupJavCacheKeyVersionByProvider[provider]; ok {
			return version
		}
	}
	if method == "lookup_actress_name" {
		if version, ok := lookupActressNameCacheKeyVersionByProvider[provider]; ok {
			return version
		}
	}
	return lookupCacheDefaultKeyVersion
}

func normalizeLookupCacheInput(method, input string) string {
	input = strings.TrimSpace(input)
	switch method {
	case "lookup_jav", "lookup_actress_code":
		return strings.ToUpper(input)
	default:
		return strings.Join(strings.Fields(input), " ")
	}
}
