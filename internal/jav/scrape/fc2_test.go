package scrape

import (
	"context"
	"errors"
	"slices"
	"testing"

	"javboss/internal/jav/scrape/jphoo"
	"javboss/internal/util"
)

func TestResolveFC2ProviderOrder(t *testing.T) {
	fallback := []Provider{ProviderAirAV, ProviderFreeJavBT, ProviderAvsox, ProviderJPHoo}
	for _, tc := range []struct {
		name               string
		hit                Provider
		avsoxErr, jphooErr error
		wantCalls          []Provider
	}{
		{"airav hit", ProviderAirAV, nil, nil, fallback[:1]},
		{"freejavbt hit", ProviderFreeJavBT, nil, nil, fallback[:2]},
		{"avsox hit", ProviderAvsox, nil, nil, fallback[:3]},
		{"avsox miss", ProviderJPHoo, ErrNotFound, nil, fallback},
		{"avsox timeout", ProviderJPHoo, context.DeadlineExceeded, nil, fallback},
		{"not found", ProviderUnknown, ErrNotFound, ErrNotFound, fallback},
		{"rate limited", ProviderUnknown, ErrNotFound, jphoo.ErrRateLimited, fallback},
		{"cooldown", ProviderUnknown, ErrNotFound, jphoo.ErrCooldown, fallback},
		{"request failed", ProviderUnknown, ErrNotFound, errors.New("request failed"), fallback},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []Provider
			providers := make(map[Provider]any)
			for _, provider := range fallback {
				providers[provider] = movieLookupFunc(func(_ context.Context, code string) (*JavInfo, error) {
					calls = append(calls, provider)
					if provider == ProviderAvsox && tc.avsoxErr != nil {
						return nil, tc.avsoxErr
					}
					if provider == ProviderJPHoo && tc.jphooErr != nil {
						return nil, tc.jphooErr
					}
					if provider != tc.hit {
						return nil, ErrNotFound
					}
					return &JavInfo{Code: code, Provider: provider}, nil
				})
			}
			client := NewMetadataClient(providers, nil)
			candidates := util.ExtractJavCodeCandidates("FC2PPV-4810487.mp4")
			info, err := client.ResolveJavByCodes(t.Context(), candidates)
			if !slices.Equal(calls, tc.wantCalls) || !errors.Is(err, tc.jphooErr) {
				t.Fatalf("calls=%v err=%v, want calls=%v err=%v", calls, err, tc.wantCalls, tc.jphooErr)
			}
			if tc.jphooErr != nil {
				if info != nil {
					t.Fatalf("unexpected result: %+v", info)
				}
			} else if info == nil || info.Provider != tc.wantCalls[len(tc.wantCalls)-1] || info.Code != "FC2-PPV-4810487" {
				t.Fatalf("unexpected FC2 result: %+v", info)
			}
		})
	}
}
