// Package airav retrieves Chinese movie metadata from AirAV.
package airav

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"javboss/internal/jav/scrape/internal/htmlutil"
	"javboss/internal/jav/scrape/internal/moviepage"
	"javboss/internal/jav/scrape/internal/parseutil"
	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/util"

	"github.com/PuerkitoBio/goquery"
)

const origin = "https://airav.io"

type Client struct{ pages *moviepage.Client }

// New uses a dedicated HTTP/2 client when client is nil.
func New(client *http.Client) *Client { return &Client{pages: moviepage.New(client)} }
func (*Client) OriginURL() string     { return origin }

var fc2 = regexp.MustCompile("^FC2[-_ ]*(?:PPV[-_ ]*)?([0-9]+)$")
var source = regexp.MustCompile("^(?:1PONDO|10MUSUME|CARIBBEANCOM|PACOPACOMAMA)[_-]?([0-9].*)$")

func normalize(code string) string {
	code = util.NormalizeJavCode(code)
	if m := fc2.FindStringSubmatch(code); m != nil {
		return "FC2-PPV-" + m[1]
	}
	return source.ReplaceAllString(code, "$1")
}

func (c *Client) LookupJavByCode(ctx context.Context, code string, releaseUnix ...int64) (*metadata.JavInfo, error) {
	code = normalize(code)
	if code == "" {
		return nil, metadata.ErrNotFound
	}
	doc, err := c.pages.Get(ctx, origin+"/search_result?kw="+url.QueryEscape(code))
	if err != nil {
		return nil, fmt.Errorf("airav search: %w", err)
	}
	var best *metadata.JavInfo
	var selection metadata.ReleaseDateSelection
	for _, target := range candidates(doc, code) {
		detail, err := c.pages.Get(ctx, target)
		if errors.Is(err, metadata.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("airav detail: %w", err)
		}
		movie := parseMovie(detail, code)
		if movie != nil && selection.Consider(movie.ReleaseUnix, releaseUnix...) {
			best = movie
			if selection.Exact() {
				break
			}
		}
	}
	if best == nil {
		return nil, metadata.ErrNotFound
	}
	return best, nil
}

func candidates(doc *goquery.Document, code string) []string {
	var targets []string
	doc.Find("div.oneVideo").Each(func(_ int, item *goquery.Selection) {
		token, _, _ := strings.Cut(htmlutil.CleanSelectionText(item.Find("h5").First()), " ")
		if normalize(token) != code {
			return
		}
		link, err := url.Parse(htmlutil.SelectionAttr(item.Find("a[href]").First(), "href"))
		if err != nil || link.Path != "/video" {
			return
		}
		if id := link.Query().Get("hid"); id != "" {
			targets = append(targets, origin+"/video?hid="+url.QueryEscape(id))
		}
	})
	return parseutil.DedupeNonEmpty(targets)
}

func parseMovie(doc *goquery.Document, code string) *metadata.JavInfo {
	text := htmlutil.CleanSelectionText
	number := text(doc.Find("li:contains('番') > span").First())
	if normalize(number) != code {
		return nil
	}
	title := text(doc.Find(".video-title h1").First())
	if token, rest, _ := strings.Cut(title, " "); normalize(token) == code {
		title = rest
	}
	if title == "" {
		return nil
	}
	info := doc.Find(".video-info")
	names := func(selector string) []string {
		return parseutil.DedupeNonEmpty(htmlutil.SelectionTexts(info.Find(selector)))
	}
	movie := &metadata.JavInfo{
		Provider:    metadata.ProviderAirAV,
		Code:        code,
		Synopsis:    text(info.Find("p").First()),
		Studio:      text(info.Find("a[href*='tag?fid=']").First()),
		Actors:      names("a[href*='actor?id=']"),
		Tags:        names("a[href*='tag?tid=']"),
		CoverURL:    parseutil.ResolveSampleImageURL(origin, htmlutil.SelectionAttr(doc.Find("meta[property='og:image']"), "content")),
		ReleaseUnix: parseutil.ParseDateUnix(text(doc.Find(".video-item .fa-clock").First().Parent())),
	}
	if isChineseTitle(title, movie.Actors) {
		movie.ZhTitle = title
	} else {
		movie.Title = title
	}
	return movie
}

// AirAV mixes Chinese translations and original titles on the same site.
// Ignore credited names only for detection. Han-only titles default to Chinese.
func isChineseTitle(title string, actors []string) bool {
	for _, name := range actors {
		title = strings.ReplaceAll(title, name, "")
	}
	hasHan := false
	for _, r := range title {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
			return false
		}
		if unicode.Is(unicode.Han, r) {
			hasHan = true
		}
	}
	return hasHan
}
