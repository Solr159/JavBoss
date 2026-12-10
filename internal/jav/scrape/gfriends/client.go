// Package gfriends resolves portrait URLs from the Gfriends file index.
package gfriends

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

const baseURL = "https://raw.githubusercontent.com/gfriends/gfriends/master/"

// Index maps exact actress names (including upstream aliases) to portrait URLs
// in increasing source quality order, as supplied by Gfriends.
type Index map[string][]string

// Lookup preserves name priority and returns distinct candidates for the first
// matching name, with higher-quality sources first. Image shape is checked later.
func (index Index) Lookup(names ...string) ([]string, bool) {
	for _, name := range names {
		if images := index[strings.ToLower(strings.TrimSpace(name))]; len(images) > 0 {
			seen := make(map[string]bool)
			candidates := make([]string, 0, len(images))
			for i := len(images) - 1; i >= 0; i-- {
				if images[i] != "" && !seen[images[i]] {
					candidates = append(candidates, images[i])
					seen[images[i]] = true
				}
			}
			if len(candidates) > 0 {
				return candidates, true
			}
		}
	}
	return nil, false
}

type Client struct {
	httpClient *http.Client
	baseURL    string
	mu         sync.Mutex
	index      Index
	loadedAt   time.Time
}

func NewClient(httpClient *http.Client) *Client {
	return &Client{httpClient: httpClient, baseURL: baseURL}
}

// Load reuses the index for a day, so each idol does not download the full tree.
// The returned index is read-only and can be shared by download workers.
func (c *Client) Load(ctx context.Context) (Index, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.index != nil && time.Since(c.loadedAt) < 24*time.Hour {
		return c.index, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"Filetree.json", nil)
	if err != nil {
		return nil, fmt.Errorf("build gfriends index request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch gfriends index: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch gfriends index: status %s", resp.Status)
	}
	const maxIndexBytes = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxIndexBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read gfriends index: %w", err)
	}
	if len(raw) > maxIndexBytes {
		return nil, errors.New("gfriends index exceeds size limit")
	}
	index, err := parseIndex(raw, c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse gfriends index: %w", err)
	}
	c.index, c.loadedAt = index, time.Now()
	return index, nil
}

func parseIndex(raw []byte, base string) (Index, error) {
	var tree struct{ Content json.RawMessage }
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, err
	}
	// Gfriends orders source folders by increasing quality. Decode in wire order
	// instead of ranging over a Go map, preserving priority for image selection.
	decoder := json.NewDecoder(bytes.NewReader(tree.Content))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, errors.New("missing gfriends content object")
	}
	index := make(Index)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		folder, ok := token.(string)
		if !ok {
			return nil, errors.New("invalid gfriends source name")
		}
		var files map[string]string
		if err := decoder.Decode(&files); err != nil {
			return nil, err
		}
		keys := make([]string, 0, len(files))
		for key := range files {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			// The key may be an alias; only the value identifies the actual file.
			filename, query, _ := strings.Cut(files[key], "?")
			if filename == "" || strings.ContainsAny(filename, "/\\") || strings.ContainsAny(folder, "/\\") {
				continue
			}
			name := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(key, path.Ext(key))))
			if name == "" {
				continue
			}
			imageURL := base + "Content/" + url.PathEscape(folder) + "/" + url.PathEscape(filename)
			if query != "" {
				imageURL += "?" + query
			}
			index[name] = append(index[name], imageURL)
		}
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if len(index) == 0 {
		return nil, errors.New("empty gfriends index")
	}
	return index, nil
}
