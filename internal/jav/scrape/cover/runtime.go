package cover

import "sync/atomic"

var active atomic.Pointer[downloader]

// Init configures downloads for scrape tasks. An empty directory disables them.
func Init(coverDir string, lookupMetadata metadataLookup) {
	active.Store(newDownloader(coverDir, lookupMetadata))
}

// Exists reports whether a valid cover is cached in the configured directory.
func Exists(code string) bool {
	manager := active.Load()
	return manager != nil && exists(manager.coverDir, code)
}

// Enabled reports whether cover downloads for scrape tasks are configured.
func Enabled() bool { return active.Load() != nil }
