package enrichment

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/task"
	"javboss/internal/util"
)

var errProfileDeferred = errors.New("profile lookup deferred during movie work")

type idolProfileRetry struct {
	at            time.Time
	retryWhenIdle bool
}

func (retry idolProfileRetry) ready(now time.Time, scraping bool) bool {
	return !now.Before(retry.at) || (retry.retryWhenIdle && !scraping)
}

func nextProfileRetry(now time.Time, results []idolActressLookupResult, deferred bool) idolProfileRetry {
	retry := idolProfileRetry{at: now.Add(24 * time.Hour), retryWhenIdle: deferred}
	for _, result := range results {
		switch {
		case errors.Is(result.err, errProfileDeferred):
			retry.retryWhenIdle = true
		case result.err != nil && !errors.Is(result.err, scrape.ErrNotFound):
			retry.at = now.Add(time.Hour)
		}
	}
	return retry
}

type idolProfileJob struct {
	retries map[int64]idolProfileRetry
}

// StartIdolProfileEnrichment periodically fills missing JAV idol profile fields.
func StartIdolProfileEnrichment(ctx context.Context, interval time.Duration) {
	job := &idolProfileJob{}
	startPeriodicJob(ctx, interval, "idol profile", job.run)
}

func (job *idolProfileJob) run(ctx context.Context) error {
	idols, err := db.Default().ListIdolsMissingProfile(ctx)
	if err != nil {
		return err
	}
	// Retain cooldowns only while the idol remains in the queue.
	retries := make(map[int64]idolProfileRetry, len(idols))
	for _, idol := range idols {
		if retry, ok := job.retries[idol.ID]; ok {
			retries[idol.ID] = retry
		}
	}
	job.retries = retries
	attempted := 0
	for _, idol := range idols {
		if err := ctx.Err(); err != nil {
			return err
		}
		scraping := task.HasActiveMovieWork()
		if !job.retries[idol.ID].ready(time.Now(), scraping) {
			continue
		}
		providers := idolProfileProviders(idol, scraping)
		if len(providers) == 0 {
			// Only group performers remain. Retry them on the next scheduled run.
			break
		}
		attempted++
		hasSoloWork := idol.CoverCode != ""
		deferred := scraping && !onlyMissingChineseName(idol)

		var code string
		names := idolLookupNames(idol.Name, idol.Aliases)
		// Results retain this priority regardless of request completion order.
		lookups := make([]idolActressLookup, len(providers))
		for index, provider := range providers {
			switch provider {
			case scrape.ProviderJavDatabase:
				var codeErr error
				code, codeErr = db.Default().FindIdolSoloCode(ctx, idol.ID)
				lookups[index] = func() (*scrape.ActressInfo, error) {
					if codeErr != nil || code == "" {
						return nil, codeErr
					}
					return scrape.LookupActressByCode(ctx, code, provider)
				}
			case scrape.ProviderAVBase, scrape.ProviderAVWiki, scrape.ProviderJavModel:
				lookups[index] = func() (*scrape.ActressInfo, error) {
					for _, name := range names {
						if (!hasSoloWork || provider == scrape.ProviderAVBase) && task.HasActiveMovieWork() {
							return nil, errProfileDeferred
						}
						info, err := scrape.LookupActressByJapaneseName(ctx, name, provider)
						if !errors.Is(err, scrape.ErrNotFound) {
							return info, err
						}
					}
					return nil, scrape.ErrNotFound
				}
			}
		}
		var infos []*scrape.ActressInfo
		results := lookupActressProfilesConcurrently(lookups...)
		for index, result := range results {
			if result.err != nil {
				if !errors.Is(result.err, errProfileDeferred) && !errors.Is(result.err, scrape.ErrNotFound) {
					logging.Error("lookup actress (%s) failed idol=%d name=%s code=%s err=%v", providers[index], idol.ID, idol.Name, code, result.err)
				}
				continue
			}
			infos = append(infos, result.info)
		}
		if !hasSoloWork && task.HasActiveMovieWork() {
			// Scraping started during the lookups. Defer the write to the next idle run.
			break
		}
		retry := nextProfileRetry(time.Now(), results, deferred)
		job.retries[idol.ID] = retry
		info := mergeActressInfosByPriority(infos...)
		if info == nil {
			continue
		}
		if info.ChineseName != "" {
			info.ChineseName = util.SimplifyChineseName(info.ChineseName)
		}
		updated, err := db.Default().UpdateIdolProfile(ctx, idol.ID, info)
		if err != nil {
			retry.at = time.Now().Add(time.Hour)
			job.retries[idol.ID] = retry
			logging.Error("update idol profile failed idol=%d name=%s err=%v", idol.ID, idol.Name, err)
			continue
		}
		if updated {
			logging.Info("idol profile updated idol=%d name=%s code=%s", idol.ID, idol.Name, code)
		}
	}
	if attempted > 0 {
		logging.Info("attempted profile enrichment for %d idols", attempted)
	}
	return nil
}

// Prefer Japanese script when the primary name is romanized.
func idolLookupNames(name string, aliases []string) []string {
	var preferred, other []string
	for _, n := range append([]string{name}, aliases...) {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if strings.IndexFunc(n, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) }) >= 0 {
			preferred = append(preferred, n)
		} else {
			other = append(other, n)
		}
	}
	return append(preferred, other...)
}

func onlyMissingChineseName(idol db.JavIdolSummary) bool {
	return idol.ChineseName == "" && idol.RomanName != "" && idol.HeightCM != nil &&
		idol.BirthDate != nil && idol.Bust != nil && idol.Waist != nil && idol.Hips != nil && idol.Cup != nil
}

// 影片刮削和女优资料共用 AVBase 限速器，刮削期间让影片优先。
func idolProfileProviders(idol db.JavIdolSummary, scraping bool) []scrape.Provider {
	if idol.CoverCode == "" && scraping {
		return nil
	}
	if onlyMissingChineseName(idol) {
		return []scrape.Provider{scrape.ProviderJavModel}
	}
	if idol.CoverCode == "" {
		return []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderAVWiki, scrape.ProviderJavModel}
	}
	providers := []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderAVWiki, scrape.ProviderJavDatabase, scrape.ProviderJavModel}
	if scraping {
		return providers[1:]
	}
	return providers
}
