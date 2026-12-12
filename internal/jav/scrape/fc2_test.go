package scrape

import (
	"context"
	"errors"
	"slices"
	"testing"

	"javboss/internal/jav/scrape/jphoo"
	"javboss/internal/util"
)

func TestResolveFC2PrefersAvsox(t *testing.T) {
	fallback := []Provider{ProviderAvsox, ProviderJPHoo}
	for _, tc := range []struct {
		name      string
		avsoxErr  error
		jphooErr  error
		wantCalls []Provider
	}{
		{"avsox hit", nil, nil, []Provider{ProviderAvsox}},
		{"avsox miss", ErrNotFound, nil, fallback},
		{"avsox timeout", context.DeadlineExceeded, nil, fallback},
		{"not found", ErrNotFound, ErrNotFound, fallback},
		{"rate limited", ErrNotFound, jphoo.ErrRateLimited, fallback},
		{"cooldown", ErrNotFound, jphoo.ErrCooldown, fallback},
		{"request failed", ErrNotFound, errors.New("request failed"), fallback},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []Provider
			providers := make(map[Provider]any)
			for _, provider := range []Provider{ProviderJPHoo, ProviderAvsox, ProviderJavDBAPI, ProviderJavDB, ProviderJavBus} {
				providers[provider] = movieLookupFunc(func(_ context.Context, code string) (*JavInfo, error) {
					calls = append(calls, provider)
					if provider == ProviderAvsox && tc.avsoxErr != nil {
						return nil, tc.avsoxErr
					}
					if provider == ProviderJPHoo && tc.jphooErr != nil {
						return nil, tc.jphooErr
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
