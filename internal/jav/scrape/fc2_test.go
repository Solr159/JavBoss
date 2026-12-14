package scrape

import (
	"context"
	"errors"
	"slices"
	"testing"

	"javboss/internal/util"
)

func TestResolveFC2ProviderOrder(t *testing.T) {
	fallback := []Provider{ProviderAirAV, ProviderFreeJavBT, ProviderAvsox}
	for _, tc := range []struct {
		name      string
		hit       Provider
		avsoxErr  error
		wantCalls []Provider
	}{
		{"airav hit", ProviderAirAV, nil, fallback[:1]},
		{"freejavbt hit", ProviderFreeJavBT, nil, fallback[:2]},
		{"avsox hit", ProviderAvsox, nil, fallback[:3]},
		{"not found", ProviderUnknown, ErrNotFound, fallback},
		{"avsox timeout", ProviderUnknown, context.DeadlineExceeded, fallback},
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
					if provider != tc.hit {
						return nil, ErrNotFound
					}
					return &JavInfo{Code: code, Provider: provider}, nil
				})
			}
			client := NewMetadataClient(providers, nil)
			candidates := util.ExtractJavCodeCandidates("FC2PPV-4810487.mp4")
			info, err := client.ResolveJavByCodes(t.Context(), candidates)
			if !slices.Equal(calls, tc.wantCalls) || !errors.Is(err, tc.avsoxErr) {
				t.Fatalf("calls=%v err=%v, want calls=%v err=%v", calls, err, tc.wantCalls, tc.avsoxErr)
			}
			if tc.avsoxErr != nil {
				if info != nil {
					t.Fatalf("unexpected result: %+v", info)
				}
			} else if info == nil || info.Provider != tc.wantCalls[len(tc.wantCalls)-1] || info.Code != "FC2-PPV-4810487" {
				t.Fatalf("unexpected FC2 result: %+v", info)
			}
		})
	}
}
