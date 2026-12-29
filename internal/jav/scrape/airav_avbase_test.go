package scrape_test

import (
	"context"
	"errors"
	"testing"

	"javboss/internal/jav/scrape"
)

func TestAirAVAndAVBaseProviders(t *testing.T) {
	for _, id := range []scrape.Provider{scrape.ProviderAirAV, scrape.ProviderAVBase} {
		t.Run(id.String(), func(t *testing.T) {
			if scrape.CapabilitiesFor(id) != (scrape.Capabilities{Movie: true, ActressByName: id == scrape.ProviderAVBase, ActressByCode: id == scrape.ProviderAVBase}) {
				t.Fatal("unexpected capabilities")
			}
			if _, err := scrape.LookupJavByCode(t.Context(), " ", id); !errors.Is(err, scrape.ErrNotFound) {
				t.Fatalf("blank code: %v", err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := scrape.LookupJavByCode(ctx, "ABC-001", id); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation: %v", err)
			}
		})
	}
}
