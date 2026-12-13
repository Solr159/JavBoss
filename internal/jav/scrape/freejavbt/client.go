// Package freejavbt retrieves movie metadata from FreeJavBT detail pages.
package freejavbt

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"

	"javboss/internal/jav/scrape/internal/htmlutil"
	"javboss/internal/jav/scrape/internal/moviepage"
	"javboss/internal/jav/scrape/internal/parseutil"
	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/util"

	"github.com/PuerkitoBio/goquery"
)

const origin = "https://freejavbt.com"

type Client struct{ pages *moviepage.Client }

func New(client *http.Client) *Client { return &Client{pages: moviepage.New(client)} }
func (*Client) OriginURL() string     { return origin }

var fc2Code = regexp.MustCompile("^FC2[-_ ]*(?:PPV[-_ ]*)?([0-9]+)$")
var titleSuffix = regexp.MustCompile("(?i)(免費AV在線看|免费AV在线看|Watch for free|Смотреть онлайн)$")
var runtime = regexp.MustCompile("(?i)^([0-9]+) *(分鐘|分钟|min|мин)")

func (c *Client) LookupJavByCode(ctx context.Context, code string, releaseUnix ...int64) (*metadata.JavInfo, error) {
	code = util.NormalizeJavCode(code)
	if code == "" || code == "." || code == ".." || strings.ContainsAny(code, `/\`) {
		return nil, metadata.ErrNotFound
	}
	number := code
	if match := fc2Code.FindStringSubmatch(code); match != nil {
		number = "FC2-" + match[1]
		code = "FC2-PPV-" + match[1]
	}
	doc, err := c.pages.Get(ctx, origin+"/"+url.PathEscape(number))
	if err != nil {
		return nil, fmt.Errorf("freejavbt detail: %w", err)
	}
	info := parseMovie(doc, number, code)
	if info == nil || !metadata.MatchesProviderReleaseDate(info.ReleaseUnix, releaseUnix...) {
		return nil, metadata.ErrNotFound
	}
	return info, nil
}

func parseMovie(doc *goquery.Document, number, code string) *metadata.JavInfo {
	// An unlisted number can return a recommendations page with HTTP 200.
	canonical := parseutil.FirstNonEmpty(
		htmlutil.SelectionAttr(doc.Find("link[rel=canonical]"), "href"),
		htmlutil.SelectionAttr(doc.Find("meta[property='og:url']"), "content"))
	u, err := url.Parse(canonical)
	if err != nil || !strings.EqualFold(path.Base(u.Path), number) {
		return nil
	}
	heading := htmlutil.CleanSelectionText(doc.Find("h1").First())
	token, title, _ := strings.Cut(heading, " ")
	title = strings.TrimSpace(titleSuffix.ReplaceAllString(title, ""))
	if !strings.EqualFold(token, number) || title == "" {
		return nil
	}

	rows := doc.Find(".single-video-meta")
	// FreeJavBT uses the same actress class for both groups of cast links.
	actresses := rows.Find("a.actress:not(.text-primary)")
	info := &metadata.JavInfo{
		Provider:     metadata.ProviderFreeJavBT,
		Code:         code,
		Title:        title,
		Actors:       parseutil.DedupeNonEmpty(htmlutil.SelectionTexts(actresses)),
		Tags:         parseutil.DedupeNonEmpty(htmlutil.SelectionTexts(rows.Find("a.btn-danger"))),
		Series:       htmlutil.CleanSelectionText(doc.Find("div.series a").First()),
		CoverURL:     parseutil.ResolveSampleImageURL(origin, htmlutil.SelectionAttr(doc.Find("meta[property='og:image']"), "content")),
		SampleImages: parseutil.ParseSampleImages(doc.Get(0), origin),
	}
	rows.Each(func(_ int, row *goquery.Selection) {
		if row.Find("a").Length() != 0 {
			return
		}
		_, value, ok := strings.Cut(htmlutil.CleanSelectionText(row), ":")
		if !ok {
			return
		}
		value = strings.TrimSpace(value)
		if minutes := runtime.FindStringSubmatch(value); minutes != nil {
			info.DurationMin = parseutil.ParseRuntimeMinutes(minutes[1])
		} else if date := parseutil.ParseDateUnix(value); date != 0 {
			info.ReleaseUnix = date
		}
	})
	return info
}
