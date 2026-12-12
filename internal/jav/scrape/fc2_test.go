package scrape

import (
	"context"
	"errors"
	"slices"
	"testing"

	"javboss/internal/jav/scrape/jphoo"
	"javboss/internal/util"
)

func TestResolveFC2OnlyUsesJPHoo(t *testing.T) {
	for _, tc := range []struct {
		name     string
		jphooErr error
	}{
		{"hit", nil},
		{"not found", ErrNotFound},
		{"rate limited", jphoo.ErrRateLimited},
		{"cooldown", jphoo.ErrCooldown},
		{"request failed", errors.New("request failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []Provider
			providers := make(map[Provider]any)
			for _, provider := range []Provider{ProviderJPHoo, ProviderAvsox, ProviderJavDBAPI, ProviderJavDB, ProviderJavBus} {
				providers[provider] = movieLookupFunc(func(_ context.Context, code string) (*JavInfo, error) {
					calls = append(calls, provider)
					if provider == ProviderJPHoo && tc.jphooErr != nil {
						return nil, tc.jphooErr
					}
					return &JavInfo{Code: code, Provider: provider}, nil
				})
			}
			client := NewMetadataClient(providers, nil)
			candidates := util.ExtractJavCodeCandidates("FC2PPV-4810487.mp4")
			info, err := client.ResolveJavByCodes(t.Context(), candidates)
			if !slices.Equal(calls, []Provider{ProviderJPHoo}) || !errors.Is(err, tc.jphooErr) {
				t.Fatalf("calls=%v err=%v, want only jphoo and err=%v", calls, err, tc.jphooErr)
			}
			if tc.jphooErr != nil {
				if info != nil {
					t.Fatalf("unexpected result: %+v", info)
				}
			} else if info == nil || info.Provider != ProviderJPHoo || info.Code != "FC2-PPV-4810487" {
				t.Fatalf("unexpected FC2 result: %+v", info)
			}
		})
	}
}
