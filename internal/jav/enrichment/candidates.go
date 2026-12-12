package enrichment

import (
	"context"
	"math/rand/v2"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

type movieLookup func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error)

func shuffleCandidates(items []db.JavEnrichmentItem) {
	rand.Shuffle(len(items), func(i, j int) {
		items[i], items[j] = items[j], items[i]
	})
}
