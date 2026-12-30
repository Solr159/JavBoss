package enrichment

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

func TestLookupActressProfilesConcurrently(t *testing.T) {
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	lookups := make([]idolActressLookup, 4)
	for index := range lookups {
		index := index
		lookups[index] = func() (*scrape.ActressInfo, error) {
			started <- struct{}{}
			<-release
			return &scrape.ActressInfo{JapaneseName: fmt.Sprintf("actress-%d", index)}, nil
		}
	}

	resultChannel := make(chan []idolActressLookupResult, 1)
	go func() {
		resultChannel <- lookupActressProfilesConcurrently(lookups...)
	}()

	for index := 0; index < len(lookups); index++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatalf("lookup %d did not start concurrently", index)
		}
	}
	close(release)

	results := <-resultChannel
	for index, result := range results {
		if result.err != nil {
			t.Fatalf("lookup %d: %v", index, result.err)
		}
		wantName := fmt.Sprintf("actress-%d", index)
		if result.info == nil || result.info.JapaneseName != wantName {
			t.Fatalf("lookup %d result = %#v, want %s", index, result.info, wantName)
		}
	}
}

func TestMergeActressInfosUsesProviderPriority(t *testing.T) {
	avWikiInfo := &scrape.ActressInfo{RomanName: "AV Wiki Roman", HeightCM: 165, Waist: 60, Bust: 85}
	javDatabaseInfo := &scrape.ActressInfo{
		RomanName:   "JavDatabase Roman",
		ChineseName: "数据库中文名",
		HeightCM:    170,
		Bust:        88,
	}
	javModelInfo := &scrape.ActressInfo{
		RomanName:   "JavModel Roman",
		ChineseName: "模型中文名",
		Bust:        90,
		Cup:         5,
	}

	avBaseInfo := &scrape.ActressInfo{HeightCM: 162, Bust: 86}
	info := mergeActressInfosByPriority(avBaseInfo, avWikiInfo, javDatabaseInfo, javModelInfo)
	if info.HeightCM != 162 || info.Bust != 86 || info.Waist != 60 || info.ChineseName != "数据库中文名" || info.Cup != 5 {
		t.Fatalf("AVBase priority or fallback failed: %#v", info)
	}
	info = mergeActressInfosByPriority(nil, avWikiInfo, javDatabaseInfo, javModelInfo)
	if info == nil {
		t.Fatal("mergeActressInfosByPriority returned nil")
	}
	if info.RomanName != "AV Wiki Roman" || info.HeightCM != 165 {
		t.Fatalf("avwiki priority fields were replaced: %#v", info)
	}
	if info.Waist != 60 || info.Bust != 85 {
		t.Fatalf("avwiki fallback fields were not used: %#v", info)
	}
	if info.ChineseName != "数据库中文名" {
		t.Fatalf("javdatabase fallback fields were not used: %#v", info)
	}
	if info.Cup != 5 {
		t.Fatalf("javmodel fallback field was not used: %#v", info)
	}
	info = mergeActressInfosByPriority(nil, javDatabaseInfo, javModelInfo)
	if info.RomanName != "JavDatabase Roman" || info.HeightCM != 170 || info.Bust != 88 || info.Cup != 5 {
		t.Fatalf("remaining providers did not fill profile when avwiki was unavailable: %#v", info)
	}
}

func TestIdolLookupNames(t *testing.T) {
	for _, tc := range []struct {
		name          string
		aliases, want []string
	}{
		{"Roman", []string{"Alias", "かな", "漢字"}, []string{"かな", "漢字", "Roman", "Alias"}},
		{"カナ", []string{"別名", " Roman "}, []string{"カナ", "別名", "Roman"}},
	} {
		if got := idolLookupNames(tc.name, tc.aliases); !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestIdolProfileProvidersDuringMovieWork(t *testing.T) {
	want := []scrape.Provider{scrape.ProviderAVWiki, scrape.ProviderJavDatabase, scrape.ProviderJavModel}
	if got := idolProfileProviders(db.JavIdolSummary{CoverCode: "ABC-001"}, true); !slices.Equal(got, want) {
		t.Fatalf("while scraping: %v", got)
	}
	if got := idolProfileProviders(db.JavIdolSummary{CoverCode: "ABC-001"}, false); !slices.Equal(got, append([]scrape.Provider{scrape.ProviderAVBase}, want...)) {
		t.Fatalf("after scraping: %v", got)
	}
	if got := idolProfileProviders(db.JavIdolSummary{}, true); len(got) != 0 {
		t.Fatalf("group only while scraping: %v", got)
	}
	if got := idolProfileProviders(db.JavIdolSummary{}, false); !slices.Equal(got, []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderAVWiki, scrape.ProviderJavModel}) {
		t.Fatalf("group only when idle: %v", got)
	}
}

func TestIdolProfileOnlyMissingChineseName(t *testing.T) {
	birth := time.Now()
	value := 1
	idol := db.JavIdolSummary{
		RomanName: "Test", BirthDate: &birth, HeightCM: &value,
		Bust: &value, Waist: &value, Hips: &value, Cup: &value,
	}
	want := []scrape.Provider{scrape.ProviderJavModel}
	if got := idolProfileProviders(idol, true); len(got) != 0 {
		t.Fatalf("group while scraping: %v", got)
	}
	for _, code := range []string{"", "ABC-001"} {
		idol.CoverCode = code
		if got := idolProfileProviders(idol, false); !slices.Equal(got, want) {
			t.Fatalf("code %q: %v", code, got)
		}
	}
	if got := idolProfileProviders(idol, true); !slices.Equal(got, want) {
		t.Fatalf("solo while scraping: %v", got)
	}
	idol.Cup = nil
	if got := idolProfileProviders(idol, false); len(got) != 4 {
		t.Fatalf("also missing cup: %v", got)
	}
}

func TestIdolProfileRetry(t *testing.T) {
	now := time.Now()
	if !(idolProfileRetry{}).ready(now, true) {
		t.Fatal("new idol should be eligible immediately")
	}
	found := idolActressLookupResult{info: &scrape.ActressInfo{HeightCM: 160}}
	miss := idolActressLookupResult{err: fmt.Errorf("lookup: %w", scrape.ErrNotFound)}
	failed := idolActressLookupResult{err: fmt.Errorf("temporary failure")}
	for _, tc := range []struct {
		name    string
		results []idolActressLookupResult
		delay   time.Duration
	}{
		{"no matches", []idolActressLookupResult{miss, miss}, 24 * time.Hour},
		{"partial profile", []idolActressLookupResult{found, miss}, 24 * time.Hour},
		{"one source failed", []idolActressLookupResult{failed, found, miss}, time.Hour},
	} {
		retry := nextProfileRetry(now, tc.results, false)
		if retry.ready(now.Add(tc.delay-time.Second), false) || !retry.ready(now.Add(tc.delay), false) {
			t.Errorf("%s: expected delay %v, got %v", tc.name, tc.delay, retry.at.Sub(now))
		}
	}
	for _, retry := range []idolProfileRetry{
		nextProfileRetry(now, []idolActressLookupResult{found}, true),
		nextProfileRetry(now, []idolActressLookupResult{{err: errProfileDeferred}}, false),
	} {
		if retry.ready(now.Add(time.Minute), true) || !retry.ready(now.Add(time.Minute), false) {
			t.Fatal("deferred lookup should resume on the next idle run")
		}
	}
}
