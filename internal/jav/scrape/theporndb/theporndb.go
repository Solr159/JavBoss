package theporndb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/jav/scrape/internal/parseutil"
	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/util"
)

// ThePornDBClient retrieves metadata from theporndb.
type ThePornDBClient struct {
	httpClient *http.Client
}

const thePornDBBearerToken = "uqtWi1LRXC2ngClxz8QrqfOERuH2qbuh89CQAiXx85088612"

// LookupJavByCode queries theporndb.
func (p *ThePornDBClient) LookupJavByCode(ctx context.Context, code string, releaseUnix ...int64) (*metadata.JavInfo, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, metadata.ErrNotFound
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	payload, err := p.fetchThePornDBJavByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	record := findThePornDBRecordByCode(payload, code, releaseUnix...)
	if record == nil {
		return nil, metadata.ErrNotFound
	}
	info := parseThePornDBJavInfo(*record)
	if info == nil {
		return nil, metadata.ErrNotFound
	}
	if info.Code == "" {
		info.Code = normalizeThePornDBCodeDisplay(code)
	}
	return info, nil
}

func (p *ThePornDBClient) fetchThePornDBJavByCode(ctx context.Context, code string) (*thePornDBResponse, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return nil, metadata.ErrNotFound
	}

	targetURL := fmt.Sprintf("https://api.theporndb.net/jav?external_id=%s", url.QueryEscape(code))
	req, err := buildThePornDBRequest(ctx, targetURL)
	if err != nil {
		return nil, err
	}

	logging.Info("theporndb request: %s", targetURL)
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, metadata.ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("theporndb: http %d", resp.StatusCode)
	}

	payload, err := decodeThePornDBResponse(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("theporndb: decode response: %w", err)
	}
	if payload == nil || len(payload.Data) == 0 {
		return nil, metadata.ErrNotFound
	}
	return payload, nil
}

func findThePornDBRecordByCode(payload *thePornDBResponse, code string, releaseUnix ...int64) *thePornDBRecord {
	if payload == nil {
		return nil
	}
	var best *thePornDBRecord
	var selection metadata.ReleaseDateSelection
	wantCode := normalizeThePornDBCode(code)
	for i := range payload.Data {
		record := &payload.Data[i]
		if normalizeThePornDBCode(record.ExternalID) != wantCode {
			continue
		}
		if selection.Consider(parseutil.ParseDateUnix(record.Date), releaseUnix...) {
			best = record
			if selection.Exact() {
				break
			}
		}
	}
	return best
}

func parseThePornDBJavInfo(item thePornDBRecord) *metadata.JavInfo {
	info := &metadata.JavInfo{
		Title:       cleanThePornDBTitle(item.Title, item.ExternalID),
		Code:        normalizeThePornDBCodeDisplay(item.ExternalID),
		ReleaseUnix: parseutil.ParseDateUnix(item.Date),
		DurationMin: parseThePornDBDurationMinutes(item.Duration),
		Tags:        parseutil.DedupeNonEmpty(collectThePornDBTagNames(item.Tags)),
		Actors:      parseutil.DedupeNonEmpty(collectThePornDBPerformerNames(item.Performers)),
		CoverURL:    strings.TrimSpace(item.Background.Full),
		Provider:    metadata.ProviderThePornDB,
	}
	if info.Title == "" && info.Code == "" && info.ReleaseUnix == 0 && info.DurationMin == 0 && len(info.Tags) == 0 && len(info.Actors) == 0 {
		return nil
	}
	return info
}

type thePornDBResponse struct {
	Data []thePornDBRecord `json:"data"`
}

type thePornDBRecord struct {
	ExternalID string `json:"external_id"`
	Title      string `json:"title"`
	Date       string `json:"date"`
	Duration   int    `json:"duration"`
	Background struct {
		Full   string `json:"full"`
		Large  string `json:"large"`
		Medium string `json:"medium"`
		Small  string `json:"small"`
	} `json:"background"`
	Performers []thePornDBPerformer `json:"performers"`
	Tags       []thePornDBTag       `json:"tags"`
}

type thePornDBPerformer struct {
	Name   string `json:"name"`
	Parent struct {
		Name     string `json:"name"`
		FullName string `json:"full_name"`
	} `json:"parent"`
}

type thePornDBTag struct {
	Name string `json:"name"`
}

func decodeThePornDBResponse(body io.Reader) (*thePornDBResponse, error) {
	var payload thePornDBResponse
	if err := json.NewDecoder(body).Decode(&payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func collectThePornDBPerformerNames(values []thePornDBPerformer) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		name := strings.TrimSpace(value.Parent.FullName)
		if name == "" {
			name = strings.TrimSpace(value.Parent.Name)
		}
		if name == "" {
			name = strings.TrimSpace(value.Name)
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

func collectThePornDBTagNames(values []thePornDBTag) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if name := strings.TrimSpace(value.Name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func parseThePornDBDurationMinutes(value int) int {
	if value <= 0 {
		return 0
	}
	return value / 60
}

func cleanThePornDBTitle(title, code string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	codePattern := regexp.QuoteMeta(strings.TrimSpace(code))
	if codePattern != "" {
		re := regexp.MustCompile(`(?i)^` + codePattern + `\s*[:：-]\s*`)
		title = re.ReplaceAllString(title, "")
	}
	re := regexp.MustCompile(`(?i)^[a-z]{2,6}[-_ ]?\d{2,5}[a-z]{0,2}\s*[:：-]\s*`)
	title = re.ReplaceAllString(title, "")
	return strings.TrimSpace(title)
}

func normalizeThePornDBCode(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	var b strings.Builder
	for _, r := range value {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeThePornDBCodeDisplay(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return ""
	}
	if strings.Contains(value, "-") {
		return value
	}
	if matches := util.CodeRe.FindStringSubmatch(value); len(matches) >= 3 {
		return strings.ToUpper(matches[1]) + "-" + strings.ToUpper(matches[2]) + strings.ToUpper(matches[3])
	}
	return value
}

// New creates a provider using the supplied non-nil HTTP client.
func New(httpClient *http.Client) *ThePornDBClient { return &ThePornDBClient{httpClient: httpClient} }

func buildThePornDBRequest(ctx context.Context, targetURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+thePornDBBearerToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; JavBoss/1.0)")

	return req, nil
}

// OriginURL identifies the origin used for availability checks.
func (p *ThePornDBClient) OriginURL() string { return "https://api.theporndb.net" }
