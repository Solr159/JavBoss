package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxExternalLinkConfigBytes = 512 * 1024
const maxExternalIconBytes = 256 * 1024

type externalLinkSite struct {
	ID       string `json:"id"`
	Builtin  string `json:"builtin,omitempty"`
	Mirror   string `json:"mirror,omitempty"`
	Name     string `json:"name,omitempty"`
	Template string `json:"template,omitempty"`
	Icon     string `json:"icon,omitempty"`
}

type externalLinksConfig struct {
	Version int                 `json:"version"`
	Sites   []externalLinkSite  `json:"sites"`
	Groups  map[string][]string `json:"groups"`
}

var builtinExternalSites = map[string]bool{
	"javlibrary": true, "javbus": true, "javdb": true,
	"javmenu": true, "missav": true, "avsox": true,
}

func externalHTTPURL(value string) (*url.URL, bool) {
	if len(value) > 2048 || strings.ContainsAny(value, "\\") || strings.IndexFunc(value, unicode.IsSpace) >= 0 {
		return nil, false
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(u.Host, "{}%") {
		return nil, false
	}
	return u, true
}

func normalizeExternalMirror(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", true
	}
	u, ok := externalHTTPURL(value)
	if !ok || (u.Path != "" && u.Path != "/") || strings.ContainsAny(value, "?#{}") {
		return "", false
	}
	return u.Scheme + "://" + u.Host, true
}

func validExternalTemplate(value string) bool {
	if !strings.Contains(value, "{code}") || strings.ContainsAny(strings.ReplaceAll(value, "{code}", ""), "{}") {
		return false
	}
	_, ok := externalHTTPURL(value)
	return ok
}

func validExternalIcon(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > base64.StdEncoding.EncodedLen(maxExternalIconBytes)+64 {
		return false
	}
	header, encoded, ok := strings.Cut(value, ",")
	if !ok {
		return false
	}
	mediaType := strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64")
	switch mediaType {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/x-icon", "image/vnd.microsoft.icon", "image/svg+xml":
	default:
		return false
	}
	if header != "data:"+mediaType+";base64" {
		return false
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(data) == 0 || len(data) > maxExternalIconBytes {
		return false
	}
	if mediaType == "image/svg+xml" {
		return validExternalSVG(data)
	}
	detected := http.DetectContentType(data)
	if mediaType == "image/vnd.microsoft.icon" {
		mediaType = "image/x-icon"
	}
	return detected == mediaType
}

// SVG icons are stored as data URLs and rendered only through img elements.
// Parse the entire document: MIME sniffing identifies SVG as generic XML/text.
func validExternalSVG(data []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	depth := 0
	seenRoot := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return seenRoot && depth == 0
		}
		if err != nil {
			return false
		}
		switch node := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				if seenRoot || node.Name.Local != "svg" || node.Name.Space != "http://www.w3.org/2000/svg" {
					return false
				}
				seenRoot = true
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(node)) != 0 {
				return false
			}
		}
	}
}

func normalizeExternalLinks(config externalLinksConfig) (string, bool) {
	if config.Version != 2 || len(config.Sites) > 32 || len(config.Groups) != 2 {
		return "", false
	}
	seen := make(map[string]bool)
	customCount := 0
	for i := range config.Sites {
		site := &config.Sites[i]
		site.ID = strings.TrimSpace(site.ID)
		if !validJavSortRuleID(site.ID) || seen[site.ID] {
			return "", false
		}
		seen[site.ID] = true
		if site.Builtin != "" {
			mirror, ok := normalizeExternalMirror(site.Mirror)
			if !builtinExternalSites[site.Builtin] || !ok || site.Name != "" || site.Template != "" || site.Icon != "" {
				return "", false
			}
			site.Mirror = mirror
		} else {
			customCount++
			site.Name = strings.TrimSpace(site.Name)
			site.Template = strings.TrimSpace(site.Template)
			if site.Mirror != "" || site.Name == "" || utf8.RuneCountInString(site.Name) > 64 || !validExternalTemplate(site.Template) || !validExternalIcon(site.Icon) {
				return "", false
			}
		}
		if builtinExternalSites[site.ID] && site.Builtin != site.ID {
			return "", false
		}
	}
	if customCount > 20 {
		return "", false
	}
	for id := range builtinExternalSites {
		if !seen[id] {
			return "", false
		}
	}
	for _, group := range []string{"censored", "uncensored"} {
		references, ok := config.Groups[group]
		if !ok || references == nil || len(references) > len(config.Sites) {
			return "", false
		}
		selected := make(map[string]bool)
		for _, id := range references {
			if !seen[id] || selected[id] {
				return "", false
			}
			selected[id] = true
		}
	}
	raw, err := json.Marshal(config)
	if err != nil || len(raw) > maxExternalLinkConfigBytes {
		return "", false
	}
	return string(raw), true
}
