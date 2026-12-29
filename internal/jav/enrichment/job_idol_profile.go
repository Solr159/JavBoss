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

// StartIdolProfileEnrichment periodically fills missing JAV idol profile fields.
func StartIdolProfileEnrichment(ctx context.Context, interval time.Duration) {
	startPeriodicJob(ctx, interval, "idol profile", EnrichIdolProfiles)
}

// EnrichIdolProfiles fills missing profile fields on jav_idol rows.
func EnrichIdolProfiles(ctx context.Context) error {
	idols, err := db.Default().ListIdolsMissingProfile(ctx)
	if err != nil {
		return err
	}
	logging.Info("found %d idols missing profile info", len(idols))
	for _, idol := range idols {
		if err := ctx.Err(); err != nil {
			return err
		}
		hasSoloWork := idol.CoverCode != ""
		var code string
		if hasSoloWork {
			code, err = db.Default().FindIdolSoloCode(ctx, idol.ID)
			if err != nil {
				logging.Error("find solo code failed idol=%s err=%v", idol.Name, err)
			}
		}
		providers := idolProfileProviders(hasSoloWork, task.HasActiveMovieWork())
		if len(providers) == 0 {
			// Only group performers remain. Retry them on the next scheduled run.
			break
		}
		names := idolLookupNames(idol.Name, idol.Aliases)
		// Results retain this priority regardless of request completion order.
		lookups := make([]idolActressLookup, len(providers))
		for index, provider := range providers {
			switch provider {
			case scrape.ProviderJavDatabase:
				if code != "" {
					lookups[index] = func() (*scrape.ActressInfo, error) {
						return scrape.LookupActressByCode(ctx, code, provider)
					}
				}
			case scrape.ProviderAVBase, scrape.ProviderAVWiki, scrape.ProviderJavModel:
				lookups[index] = func() (*scrape.ActressInfo, error) {
					for _, name := range names {
						if (!hasSoloWork || provider == scrape.ProviderAVBase) && task.HasActiveMovieWork() {
							return nil, nil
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
		for index, result := range lookupActressProfilesConcurrently(lookups...) {
			if result.err != nil {
				if !errors.Is(result.err, scrape.ErrNotFound) {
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
		info := mergeActressInfosByPriority(infos...)
		if info == nil {
			continue
		}
		if info.ChineseName != "" {
			info.ChineseName = util.SimplifyChineseName(info.ChineseName)
		}
		updated, err := db.Default().UpdateIdolProfile(ctx, idol.ID, info)
		if err != nil {
			logging.Error("update idol profile failed idol=%d name=%s err=%v", idol.ID, idol.Name, err)
			continue
		}
		if updated {
			logging.Info("idol profile updated idol=%d name=%s code=%s", idol.ID, idol.Name, code)
		}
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

// 影片刮削和女优资料共用 AVBase 限速器，刮削期间让影片优先。
func idolProfileProviders(hasSoloWork, scraping bool) []scrape.Provider {
	if !hasSoloWork {
		if scraping {
			return nil
		}
		return []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderAVWiki, scrape.ProviderJavModel}
	}
	providers := []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderAVWiki, scrape.ProviderJavDatabase, scrape.ProviderJavModel}
	if scraping {
		return providers[1:]
	}
	return providers
}
