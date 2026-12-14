package parseutil

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// CensorStateFromLinks reads category paths only within the movie's metadata.
// Missing or conflicting categories leave the state unknown.
func CensorStateFromLinks(details *goquery.Selection) *bool {
	var censored, uncensored bool
	details.Find("a[href]").Each(func(_ int, link *goquery.Selection) {
		href, _ := link.Attr("href")
		u, err := url.Parse(strings.TrimSpace(href))
		if err != nil {
			return
		}
		category, rest, _ := strings.Cut(strings.Trim(u.Path, "/"), "/")
		if rest == "" {
			return
		}
		switch category {
		case "censored":
			censored = true
		case "uncensored":
			uncensored = true
		}
	})
	if censored == uncensored {
		return nil
	}
	return &uncensored
}
