// Package avbase reads movie metadata embedded in AVBASE's public pages.
package avbase

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"javboss/internal/jav/scrape/internal/moviepage"
	"javboss/internal/jav/scrape/internal/parseutil"
	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/util"

	"github.com/PuerkitoBio/goquery"
)

const origin = "https://www.avbase.net"

type Client struct{ pages *moviepage.Client }

// New uses a dedicated HTTP/2 client when client is nil.
func New(client *http.Client) *Client { return &Client{pages: moviepage.New(client)} }
func (*Client) OriginURL() string     { return origin }

type reference struct {
	ID     string `json:"work_id"`
	Prefix string `json:"prefix"`
}

type named struct{ Name string }

type product struct {
	Maker, Series named
	Image         string                  `json:"image_url"`
	Thumbnail     string                  `json:"thumbnail_url"`
	Samples       []struct{ S, L string } `json:"sample_image_urls"`
	ItemInfo      struct{ Volume json.RawMessage }
}

type actor struct {
	Name, Note string
	Talent     struct{ ID int }
}

type work struct {
	reference
	Title    string
	MinDate  string `json:"min_date"`
	Casts    []struct{ Actor actor }
	Genres   []named
	Products []product
}

func decode(doc *goquery.Document, dest any) error {
	var data struct {
		Props struct{ PageProps json.RawMessage }
	}
	if err := json.Unmarshal([]byte(doc.Find("script#__NEXT_DATA__").Text()), &data); err != nil {
		return fmt.Errorf("avbase page data: %w", err)
	}
	if err := json.Unmarshal(data.Props.PageProps, dest); err != nil {
		return fmt.Errorf("avbase page props: %w", err)
	}
	return nil
}

var separators = strings.NewReplacer("-", "", "_", "", " ", "")
var compactNumber = regexp.MustCompile("^([A-Z0-9]*[A-Z])([0-9]+)$")
var trailingNumber = regexp.MustCompile("^([A-Z0-9]*[A-Z])0*([0-9]+)$")

func key(code string) string {
	return trailingNumber.ReplaceAllString(separators.Replace(util.NormalizeJavCode(code)), "$1-$2")
}

type result struct {
	reference
	Products []struct {
		ID string `json:"product_id"`
	}
}

// Different catalogs reuse work IDs. Prefer a matching product ID, then
// the canonical unprefixed entry. Never choose by search result order.
func selectWork(results []result, code string) (reference, bool) {
	target := key(code)
	var best reference
	bestRank := -1
	ambiguous := false
	for _, r := range results {
		if key(r.ID) != target {
			continue
		}
		rank := 0
		if r.Prefix == "" {
			rank++
		}
		for _, p := range r.Products {
			if key(p.ID) == target {
				rank += 2
				break
			}
		}
		if rank > bestRank {
			best, bestRank, ambiguous = r.reference, rank, false
		} else if rank == bestRank && best != r.reference {
			ambiguous = true
		}
	}
	return best, ambiguous
}

func (c *Client) LookupJavByCode(ctx context.Context, code string, releaseUnix ...int64) (*metadata.JavInfo, error) {
	item, err := c.lookupWork(ctx, code)
	if err != nil {
		return nil, err
	}
	info := item.movieInfo()
	if !metadata.MatchesProviderReleaseDate(info.ReleaseUnix, releaseUnix...) {
		return nil, metadata.ErrNotFound
	}
	return info, nil
}

func (c *Client) lookupWork(ctx context.Context, code string) (*work, error) {
	code = util.NormalizeJavCode(code)
	if key(code) == "" {
		return nil, metadata.ErrNotFound
	}
	compact := separators.Replace(code)
	dashed := compactNumber.ReplaceAllString(compact, "$1-$2")
	for _, term := range parseutil.DedupeNonEmpty([]string{code, compact, dashed}) {
		doc, err := c.pages.Get(ctx, origin+"/works?q="+url.QueryEscape(term))
		if err != nil {
			return nil, fmt.Errorf("avbase search: %w", err)
		}
		var search struct{ Works []result }
		if err = decode(doc, &search); err != nil {
			return nil, err
		}
		hit, ambiguous := selectWork(search.Works, code)
		if ambiguous {
			return nil, metadata.ErrNotFound
		}
		if hit.ID == "" {
			continue
		}
		path := url.PathEscape(hit.ID)
		if hit.Prefix != "" {
			path = url.PathEscape(hit.Prefix) + ":" + path
		}
		detail, err := c.pages.Get(ctx, origin+"/works/"+path)
		if err != nil {
			return nil, fmt.Errorf("avbase detail: %w", err)
		}
		var page struct{ Work work }
		if err = decode(detail, &page); err != nil {
			return nil, err
		}
		if page.Work.reference != hit || strings.TrimSpace(page.Work.Title) == "" {
			return nil, metadata.ErrNotFound
		}
		return &page.Work, nil
	}
	return nil, metadata.ErrNotFound
}

func release(value string) int64 {
	// JS dates carry a local calendar day followed by time and zone.
	fields := strings.Fields(value)
	if len(fields) >= 4 {
		if day, err := time.Parse("Mon Jan 2 2006", strings.Join(fields[:4], " ")); err == nil {
			return day.Unix()
		}
	}
	return parseutil.ParseDateUnix(value)
}

func duration(value json.RawMessage) int {
	s := strings.Trim(string(value), "\"")
	if clock, err := time.Parse("15:04:05", s); err == nil {
		return 60*clock.Hour() + clock.Minute()
	}
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}
	return 0
}

func (w work) movieInfo() *metadata.JavInfo {
	info := &metadata.JavInfo{
		Code:        w.ID,
		Title:       strings.TrimSpace(w.Title),
		Provider:    metadata.ProviderAVBase,
		ReleaseUnix: release(w.MinDate),
	}
	for _, cast := range w.Casts {
		if cast.Actor.Note != "男優" {
			info.Actors = append(info.Actors, cast.Actor.Name)
		}
	}
	for _, genre := range w.Genres {
		info.Tags = append(info.Tags, genre.Name)
	}
	info.Actors = parseutil.DedupeNonEmpty(info.Actors)
	info.Tags = parseutil.DedupeNonEmpty(info.Tags)
	var thumbnail string
	for _, p := range w.Products {
		info.Studio = parseutil.FirstNonEmpty(info.Studio, p.Maker.Name)
		info.Series = parseutil.FirstNonEmpty(info.Series, p.Series.Name)
		if info.DurationMin == 0 {
			info.DurationMin = duration(p.ItemInfo.Volume)
		}
		if info.CoverURL == "" {
			info.CoverURL = parseutil.ResolveSampleImageURL(origin, p.Image)
		}
		thumbnail = parseutil.FirstNonEmpty(thumbnail, p.Thumbnail)
		if len(info.SampleImages) == 0 {
			seen := make(map[string]struct{})
			for _, image := range p.Samples {
				parseutil.AppendSampleImage(&info.SampleImages, seen, parseutil.ResolveSampleImageURL(origin, image.S), parseutil.ResolveSampleImageURL(origin, image.L))
			}
		}
	}
	if info.CoverURL == "" {
		info.CoverURL = parseutil.ResolveSampleImageURL(origin, thumbnail)
	}
	return info
}
