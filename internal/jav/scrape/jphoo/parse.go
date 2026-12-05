package jphoo

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"javboss/internal/jav/scrape/internal/parseutil"
	"javboss/internal/jav/scrape/metadata"

	"github.com/PuerkitoBio/goquery"
)

type namedEntity struct {
	Name string `json:"name"`
}

type movieData struct {
	Type              string        `json:"@type"`
	Identifier        string        `json:"identifier"`
	Name              string        `json:"name"`
	Image             string        `json:"image"`
	DatePublished     string        `json:"datePublished"`
	Duration          string        `json:"duration"`
	Genre             []string      `json:"genre"`
	Actor             []namedEntity `json:"actor"`
	ProductionCompany namedEntity   `json:"productionCompany"`
}

func parseMovie(doc *goquery.Document, pageURL, code string) (*metadata.JavInfo, error) {
	var movie *movieData
	var decodeErr error
	doc.Find(`script[type="application/ld+json"]`).Each(func(_ int, script *goquery.Selection) {
		var data movieData
		if err := json.Unmarshal([]byte(script.Text()), &data); err != nil {
			decodeErr = err
			return
		}
		if data.Type == "Movie" && (movie == nil || normalizeCode(data.Identifier) == normalizeCode(code)) {
			movie = &data
		}
	})
	if movie == nil {
		if decodeErr != nil {
			return nil, fmt.Errorf("jphoo: decode movie metadata: %w", decodeErr)
		}
		return nil, fmt.Errorf("jphoo: missing movie metadata")
	}
	if strings.TrimSpace(movie.Identifier) == "" || strings.TrimSpace(movie.Name) == "" {
		return nil, fmt.Errorf("jphoo: incomplete movie metadata")
	}
	if normalizeCode(movie.Identifier) != normalizeCode(code) {
		return nil, metadata.ErrNotFound
	}
	info := &metadata.JavInfo{
		Code: strings.TrimSpace(movie.Identifier), Title: strings.TrimSpace(movie.Name),
		Studio:      strings.TrimSpace(movie.ProductionCompany.Name),
		ReleaseUnix: parseutil.ParseDateUnix(movie.DatePublished), DurationMin: durationMinutes(movie.Duration),
		Tags: parseutil.DedupeNonEmpty(movie.Genre), CoverURL: imageURL(pageURL, movie.Image),
		Provider: metadata.ProviderJPHoo,
	}
	// Actor names follow the page locale. lookup uses the English page's cast
	// (Japanese original names) while preserving other fields from the zh-TW page.
	for _, actor := range movie.Actor {
		info.Actors = append(info.Actors, actor.Name)
	}
	info.Actors = parseutil.DedupeNonEmpty(info.Actors)
	// Scope supplementary fields to the movie's main information, excluding recommendations.
	header := doc.Find("main article header").First()
	info.Series = strings.TrimSpace(header.Parent().Find(`a[href^="/zh-TW/series/"]`).First().Text())
	header.Find("h1 span[aria-hidden=true] span").Each(func(_ int, badge *goquery.Selection) {
		switch strings.TrimSpace(badge.Text()) {
		case "有码", "有碼":
			value := false
			info.IsUncensored = &value
		case "无码", "無碼":
			value := true
			info.IsUncensored = &value
		}
	})
	seen := make(map[string]struct{})
	doc.Find("main article img[data-full]").Each(func(_ int, img *goquery.Selection) {
		thumbnail, _ := img.Attr("src")
		detail, _ := img.Attr("data-full")
		parseutil.AppendSampleImage(&info.SampleImages, seen, imageURL(pageURL, thumbnail), imageURL(pageURL, detail))
	})
	return info, nil
}

var isoDuration = regexp.MustCompile(`^PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?$`)

func durationMinutes(value string) int {
	parts := isoDuration.FindStringSubmatch(strings.TrimSpace(value))
	if parts == nil {
		return 0
	}
	hours, _ := strconv.Atoi(parts[1])
	minutes, _ := strconv.Atoi(parts[2])
	return hours*60 + minutes
}

func imageURL(base, raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return ""
	}
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	resolved := baseURL.ResolveReference(ref)
	if (resolved.Scheme != "https" && resolved.Scheme != "http") || resolved.Host == "" || resolved.User != nil {
		return ""
	}
	return resolved.String()
}
