package avbase

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"javboss/internal/jav/scrape/internal/parseutil"
	"javboss/internal/jav/scrape/metadata"
)

func (c *Client) LookupActressByCode(ctx context.Context, code string) (*metadata.ActressInfo, error) {
	item, err := c.lookupWork(ctx, code)
	if err != nil {
		return nil, err
	}
	actress, ok := item.soloActress()
	if !ok {
		return nil, metadata.ErrNotFound
	}
	return c.lookupTalent(ctx, actress.Name, actress.Talent.ID)
}

func (c *Client) LookupActressByName(ctx context.Context, name string) (*metadata.ActressInfo, error) {
	return c.lookupTalent(ctx, strings.TrimSpace(name), 0)
}

type talentPage struct {
	Talent  talent
	Talents []struct{ ID int }
}

func (c *Client) lookupTalent(ctx context.Context, name string, expectedID int) (*metadata.ActressInfo, error) {
	if name == "" || name == "." || name == ".." {
		return nil, metadata.ErrNotFound
	}
	profileURL := origin + "/talents/" + url.PathEscape(name)
	doc, err := c.pages.Get(ctx, profileURL)
	if err != nil {
		return nil, fmt.Errorf("avbase actress: %w", err)
	}
	var page talentPage
	if err := decode(doc, &page); err != nil {
		return nil, err
	}
	// Names can be shared by different people or change between works.
	if expectedID == 0 && !page.matchesName(name) {
		return nil, metadata.ErrNotFound
	}
	return page.Talent.profile(expectedID, profileURL)
}

func (page talentPage) matchesName(name string) bool {
	for _, candidate := range page.Talents {
		if candidate.ID != page.Talent.ID {
			return false
		}
	}
	return page.Talent.Primary.Name == name || slices.Contains(page.Talent.Actors, named{Name: name})
}

func (person talent) profile(expectedID int, profileURL string) (*metadata.ActressInfo, error) {
	if person.ID <= 0 || (expectedID != 0 && person.ID != expectedID) {
		return nil, metadata.ErrNotFound
	}
	basic := person.Meta.Basic
	measurement := func(raw json.RawMessage) int {
		value, err := strconv.Atoi(strings.TrimSpace(strings.Trim(string(raw), "\"")))
		if err != nil || value < 0 {
			return 0
		}
		return value
	}
	return &metadata.ActressInfo{
		JapaneseName: strings.TrimSpace(person.Primary.Name),
		HeightCM:     measurement(basic.Height),
		Bust:         measurement(basic.Bust),
		Waist:        measurement(basic.Waist),
		Hips:         measurement(basic.Hip),
		BirthDate:    parseutil.ParseBirthDateUnix(basic.Birthday),
		Cup:          parseutil.CupLetterToNumber(basic.Cup),
		ProfileURL:   profileURL,
	}, nil
}

func (item *work) soloActress() (actor, bool) {
	var solo actor
	for _, cast := range item.Casts {
		candidate := cast.Actor
		if candidate.Note == "男優" {
			continue
		}
		candidate.Name = strings.TrimSpace(candidate.Name)
		if candidate.Name == "" || candidate.Talent.ID <= 0 || solo.Talent.ID != 0 && solo.Talent.ID != candidate.Talent.ID {
			return actor{}, false
		}
		solo = candidate
	}
	return solo, solo.Talent.ID != 0
}

type talent struct {
	ID      int
	Primary named
	Actors  []named
	Meta    struct {
		Basic struct {
			Birthday, Cup            string
			Height, Bust, Waist, Hip json.RawMessage
		} `json:"basic_info"`
	}
}
