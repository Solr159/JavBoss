package scrape

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"javboss/internal/util"
)

func TestResolveJavByCodes(t *testing.T) {
	requestErr := errors.New("request failed")
	secondErr := errors.New("second request failed")
	type attempt struct {
		provider Provider
		code     string
	}
	first := attempt{ProviderJavMenu, "GANA-001"}
	second := attempt{ProviderJavBus, "GANA-001"}
	third := attempt{ProviderJavBus, "STARS-001"}
	fourth := attempt{ProviderAvmoo, "STARS-001"}
	fifth := attempt{ProviderJavBus, "123456_001"}
	sixth := attempt{ProviderAvsox, "123456_001"}
	seventh := attempt{ProviderJavBus, "123456_002"}
	eighth := attempt{ProviderAvsox, "123456_002"}
	fc2 := attempt{ProviderAirAV, "FC2-PPV-1234567"}
	fc2Fallback := attempt{ProviderAvsox, fc2.code}
	all := []attempt{first, second, third, fourth, fifth, sixth, seventh, eighth, fc2, {ProviderFreeJavBT, fc2.code}, fc2Fallback}
	for _, tc := range []struct {
		name       string
		hit        attempt
		errors     map[attempt]error
		empty      attempt
		wantCalls  []attempt
		wantErrors []error
	}{
		{name: "first hit stops all lookups", hit: first, wantCalls: all[:1]},
		{name: "provider fallback", hit: second, wantCalls: all[:2]},
		{name: "censored candidates first", hit: fourth, wantCalls: all[:4]},
		{name: "uncensored candidates try javbus before avsox", hit: sixth, wantCalls: all[:6]},
		{name: "uncensored hit skips fc2", hit: eighth, wantCalls: all[:8]},
		{name: "fc2 follows all censored and uncensored misses", hit: fc2, wantCalls: all[:9]},
		{name: "fc2 hit supersedes earlier failures", hit: fc2Fallback, errors: map[attempt]error{first: requestErr, sixth: secondErr}, wantCalls: all},
		{name: "request failure falls back", hit: second, errors: map[attempt]error{first: requestErr}, wantCalls: all[:2]},
		{name: "empty result falls back", empty: first, hit: second, wantCalls: all[:2]},
		{name: "all not found", wantCalls: all, wantErrors: []error{ErrNotFound}},
		{name: "request failures retained", errors: map[attempt]error{first: requestErr, sixth: secondErr}, wantCalls: all, wantErrors: []error{requestErr, secondErr}},
		{name: "provider timeout falls back", errors: map[attempt]error{first: context.DeadlineExceeded}, hit: second, wantCalls: all[:2]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []attempt
			providers := make(map[Provider]any)
			want := &JavInfo{Code: tc.hit.code, Provider: tc.hit.provider, Title: "matched"}
			for _, provider := range []Provider{ProviderJavMenu, ProviderJavBus, ProviderAvmoo, ProviderAirAV, ProviderFreeJavBT, ProviderAvsox} {
				providers[provider] = movieLookupFunc(func(ctx context.Context, code string) (*JavInfo, error) {
					call := attempt{provider, code}
					calls = append(calls, call)
					if err := tc.errors[call]; err != nil {
						return nil, err
					}
					if call == tc.hit {
						return want, nil
					}
					if call == tc.empty {
						return nil, nil
					}
					return nil, fmt.Errorf("lookup: %w", ErrNotFound)
				})
			}
			client := NewMetadataClient(providers, nil)
			info, err := client.ResolveJavByCodes(t.Context(), util.JavCodeCandidates{
				Censored:   []string{"GANA-001", "STARS-001"},
				Uncensored: []string{"123456_001", "123456_002"},
				FC2:        []string{fc2.code},
			})
			if !reflect.DeepEqual(calls, tc.wantCalls) {
				t.Fatalf("calls = %v, want %v", calls, tc.wantCalls)
			}
			if len(tc.wantErrors) == 0 {
				if err != nil || info != want {
					t.Fatalf("result = %+v, %v; want first matching metadata", info, err)
				}
				return
			}
			if info != nil {
				t.Fatalf("unexpected result: %+v", info)
			}
			for _, wantErr := range tc.wantErrors {
				if !errors.Is(err, wantErr) {
					t.Fatalf("error = %v, want %v", err, wantErr)
				}
			}
			if tc.errors != nil && (errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "provider=javmenu code=GANA-001")) {
				t.Fatalf("lookup failures must retain context and be distinct from not found: %v", err)
			}
		})
	}
}

func TestResolveJavByCodesOverlappingCandidates(t *testing.T) {
	uncensored, censored := true, false
	for _, tc := range []struct {
		name          string
		first, second []string
		busHits       map[string]*bool
		wantCode      string
		wantCalls     []string
	}{
		{
			name:  "later censored hit wins",
			first: []string{"ABC-123", "DEF-456"}, second: []string{"ABC-123"},
			busHits:  map[string]*bool{"ABC-123": &uncensored, "DEF-456": &censored},
			wantCode: "DEF-456", wantCalls: []string{"javbus ABC-123", "javbus DEF-456"},
		},
		{
			name:  "uncensored candidates are queried again in their own order",
			first: []string{"ABC-123", "DEF-456"}, second: []string{"DEF-456", "ABC-123"},
			busHits:  map[string]*bool{"ABC-123": &uncensored, "DEF-456": &uncensored},
			wantCode: "DEF-456", wantCalls: []string{"javbus ABC-123", "javbus DEF-456", "javbus DEF-456"},
		},
		{
			name:  "keep original digits for uncensored lookup",
			first: []string{"HEYZO-945"}, second: []string{"HEYZO-0945"},
			busHits:  map[string]*bool{"HEYZO-945": &uncensored, "HEYZO-0945": &uncensored},
			wantCode: "HEYZO-0945", wantCalls: []string{"javbus HEYZO-945", "javbus HEYZO-0945"},
		},
		{
			name:  "uncensored group retries javbus before avsox",
			first: []string{"IPX-633"}, second: []string{"IPX-633"},
			wantCode: "IPX-633", wantCalls: []string{"javbus IPX-633", "javbus IPX-633", "avsox IPX-633"},
		},
		{
			name:  "avmoo miss does not skip javbus for the same code",
			first: []string{"AP-123"}, second: []string{"AP-123"},
			busHits:  map[string]*bool{"AP-123": &uncensored},
			wantCode: "AP-123", wantCalls: []string{"avmoo AP-123", "javbus AP-123"},
		},
		{
			name:  "uncensored rule can find a censored work",
			first: []string{"YOGU-031"}, second: []string{"YOGU-31"},
			busHits:  map[string]*bool{"YOGU-31": &censored},
			wantCode: "YOGU-31", wantCalls: []string{"javbus YOGU-031", "javbus YOGU-31"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			client := NewMetadataClient(map[Provider]any{
				ProviderAvmoo: movieLookupFunc(func(_ context.Context, code string) (*JavInfo, error) {
					calls = append(calls, "avmoo "+code)
					return nil, ErrNotFound
				}),
				ProviderJavBus: movieLookupFunc(func(_ context.Context, code string) (*JavInfo, error) {
					calls = append(calls, "javbus "+code)
					flag, ok := tc.busHits[code]
					if !ok {
						return nil, ErrNotFound
					}
					return &JavInfo{Code: code, IsUncensored: flag}, nil
				}),
				ProviderAvsox: movieLookupFunc(func(_ context.Context, code string) (*JavInfo, error) {
					calls = append(calls, "avsox "+code)
					return &JavInfo{Code: code, IsUncensored: &uncensored}, nil
				}),
			}, nil)
			info, err := client.ResolveJavByCodes(t.Context(), util.JavCodeCandidates{Censored: tc.first, Uncensored: tc.second})
			if err != nil || info == nil || info.Code != tc.wantCode || !reflect.DeepEqual(calls, tc.wantCalls) {
				t.Fatalf("info=%+v err=%v calls=%v, want %s via %v", info, err, calls, tc.wantCode, tc.wantCalls)
			}
		})
	}
}

func TestResolveJavByCodesEmptyCandidates(t *testing.T) {
	client := NewMetadataClient(map[Provider]any{}, nil)
	info, err := client.ResolveJavByCodes(t.Context(), util.JavCodeCandidates{})
	if info != nil || !errors.Is(err, ErrNotFound) {
		t.Fatalf("result = %+v, %v; want not found", info, err)
	}
}

func TestResolveJavByCodesUncensoredCandidatesOnly(t *testing.T) {
	want := &JavInfo{Code: "123456_001", Provider: ProviderJavBus}
	client := NewMetadataClient(map[Provider]any{
		ProviderJavBus: movieLookupFunc(func(_ context.Context, code string) (*JavInfo, error) {
			if code != want.Code {
				t.Fatalf("code = %q, want %q", code, want.Code)
			}
			return want, nil
		}),
	}, nil)
	info, err := client.ResolveJavByCodes(t.Context(), util.JavCodeCandidates{Uncensored: []string{want.Code}})
	if err != nil || info != want {
		t.Fatalf("result = %+v, %v; want uncensored metadata", info, err)
	}
}

func TestResolveJavByCodesCancellation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		before    bool
		deadline  bool
		returnHit bool
	}{
		{name: "already cancelled", before: true},
		{name: "expired deadline", before: true, deadline: true},
		{name: "cancelled during lookup"},
		{name: "cancelled despite returned hit", returnHit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			wantErr := context.Canceled
			if tc.deadline {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 0)
				wantErr = context.DeadlineExceeded
			}
			defer cancel()
			if tc.before {
				cancel()
			}
			calls := 0
			client := NewMetadataClient(map[Provider]any{
				ProviderJavMenu: movieLookupFunc(func(got context.Context, _ string) (*JavInfo, error) {
					calls++
					if got != ctx {
						t.Fatal("context was not preserved")
					}
					cancel()
					if tc.returnHit {
						return &JavInfo{Code: "GANA-001"}, nil
					}
					return nil, got.Err()
				}),
				ProviderJavBus: movieLookupFunc(func(context.Context, string) (*JavInfo, error) {
					t.Fatal("fallback called after cancellation")
					return nil, nil
				}),
			}, nil)
			info, err := client.ResolveJavByCodes(ctx, util.JavCodeCandidates{Censored: []string{"GANA-001"}})
			if info != nil || !errors.Is(err, wantErr) {
				t.Fatalf("result = %+v, %v; want %v", info, err, wantErr)
			}
			wantCalls := 1
			if tc.before {
				wantCalls = 0
			}
			if calls != wantCalls {
				t.Fatalf("lookup calls = %d, want %d", calls, wantCalls)
			}
		})
	}
}

func TestProvidersForCode(t *testing.T) {
	tests := []struct {
		name  string
		code  string
		group codeGroup
		want  []Provider
	}{
		{
			name:  "fc2 provider order",
			group: fc2Group,
			code:  "FC2-PPV-123",
			want:  []Provider{ProviderAirAV, ProviderFreeJavBT, ProviderAvsox},
		},
		{
			name:  "uncensored ignores censored prefix rules",
			group: uncensoredGroup,
			code:  "AP-001",
			want:  []Provider{ProviderJavBus, ProviderAvsox},
		},
		{
			name: "gana uses javmenu then javbus",
			code: "gana-1234",
			want: []Provider{ProviderJavMenu, ProviderJavBus},
		},
		{
			name: "stars uses javbus then avmoo",
			code: " STARS-001 ",
			want: []Provider{ProviderJavBus, ProviderAvmoo},
		},
		{
			name: "ap uses avmoo",
			code: "ap-001",
			want: []Provider{ProviderAvmoo},
		},
		{
			name: "other uses javbus",
			code: "IPX-228",
			want: []Provider{ProviderJavBus},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := providersForCode(tt.code, tt.group)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("providersForCode(%q, %q) = %#v, want %#v", tt.code, tt.group, got, tt.want)
			}
		})
	}
}

func TestResolveJavByCodesReportsLookupRules(t *testing.T) {
	const code = "FUN-2048"
	uncensored := true
	for _, test := range []struct {
		name   string
		result *JavInfo
		err    error
		want   []Attempt
	}{
		{
			name: "same code in two groups reuses cached miss",
			err:  ErrNotFound,
			want: []Attempt{
				{Provider: "javbus", Code: code, CodeGroup: "censored", Status: "not_found"},
				{Provider: "javbus", Code: code, CodeGroup: "uncensored", Status: "not_found", Cached: true},
				{Provider: "avsox", Code: code, CodeGroup: "uncensored", Status: "failed"},
				{Provider: "airav", Code: "FC2-PPV-1234567", CodeGroup: "fc2", Status: "success"},
			},
		},
		{
			name:   "uncensored result accepted only after switching rules",
			result: &JavInfo{Code: code, IsUncensored: &uncensored},
			want: []Attempt{
				{Provider: "javbus", Code: code, CodeGroup: "censored", Status: "type_mismatch"},
				{Provider: "javbus", Code: code, CodeGroup: "uncensored", Status: "success", Cached: true},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := NewMetadataClient(map[Provider]any{
				ProviderJavBus: movieLookupFunc(func(context.Context, string) (*JavInfo, error) {
					return test.result, test.err
				}),
				ProviderAvsox: movieLookupFunc(func(context.Context, string) (*JavInfo, error) {
					return nil, errors.New("request failed")
				}),
				ProviderAirAV: movieLookupFunc(func(_ context.Context, code string) (*JavInfo, error) {
					return &JavInfo{Code: code}, nil
				}),
			}, newMemoryLookupCache())
			var events []Attempt
			ctx := WithObserver(t.Context(), func(event Attempt) {
				event.Duration = 0
				events = append(events, event)
			})
			_, err := client.ResolveJavByCodes(ctx, util.JavCodeCandidates{
				Censored: []string{code}, Uncensored: []string{code}, FC2: []string{"FC2-PPV-1234567"},
			})
			if err != nil {
				t.Fatal(err)
			}
			var want []Attempt
			for _, attempt := range test.want {
				started := attempt
				started.Status, started.Cached = "running", false
				want = append(want, started, attempt)
			}
			if !reflect.DeepEqual(events, want) {
				t.Fatalf("events = %+v, want %+v", events, want)
			}
		})
	}
}
