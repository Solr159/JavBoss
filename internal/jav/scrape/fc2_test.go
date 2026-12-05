package scrape

import (
	"context"
	"testing"

	"javboss/internal/util"
)

func TestResolveFC2UsesAvsox(t *testing.T) {
	providers := make(map[Provider]any)
	for _, provider := range []Provider{ProviderJavDBAPI, ProviderJavDB, ProviderJavBus} {
		providers[provider] = movieLookupFunc(func(context.Context, string) (*JavInfo, error) {
			t.Errorf("FC2 lookup unexpectedly called %s", provider)
			return nil, ErrNotFound
		})
	}
	calls := 0
	providers[ProviderAvsox] = movieLookupFunc(func(_ context.Context, code string) (*JavInfo, error) {
		calls++
		return &JavInfo{Code: code, Provider: ProviderAvsox}, nil
	})
	client := NewMetadataClient(providers, nil)
	for _, filename := range []string{"FC2PPV-4810487.mp4", "fc2-ppv-1234567.mp4"} {
		codes := util.ExtractCodeFromName(filename)
		if len(codes) == 0 {
			t.Fatalf("no codes extracted from %s", filename)
		}
		for _, fallback := range [][]string{util.ExtractUncensoredCodesFromName(filename), codes} {
			calls = 0
			info, err := client.ResolveJavByCodes(context.Background(), codes, fallback)
			if err != nil || info == nil || info.Provider != ProviderAvsox || info.Code != codes[0] || calls != 1 {
				t.Fatalf("info=%+v err=%v calls=%d", info, err, calls)
			}
		}
	}
}
