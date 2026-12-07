package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestExternalLinkValidation(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"https://mirror.example:8443/", true},
		{"http://192.168.1.2:8080", true},
		{"http://[::1]:8080", true},
		{"", true},
		{"https://example.com/path", false},
		{"https://example.com?", false},
		{"https://example.com#", false},
		{"https://user:password@example.com", false},
		{"javascript:alert(1)", false},
		{"//example.com", false},
		{"https://example.com\\@evil.test", false},
	} {
		t.Run("mirror/"+tc.value, func(t *testing.T) {
			if _, ok := normalizeExternalMirror(tc.value); ok != tc.valid {
				t.Fatalf("valid=%v, want %v", ok, tc.valid)
			}
		})
	}
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"https://example.com/search?q={code}", true},
		{"https://example.com/{code}?q={code}#result", true},
		{"http://192.168.1.2:8080/{code}", true},
		{"https://example.com/search", false},
		{"https://{code}.example.com/", false},
		{"https://example.com/{title}", false},
		{"https://example.com/{{code}}", false},
		{"https://example.com/{code}/{unknown}", false},
		{"javascript:alert('{code}')", false},
		{"https://user@example.com/{code}", false},
		{"https://example.com/has space/{code}", false},
	} {
		t.Run("template/"+tc.value, func(t *testing.T) {
			if ok := validExternalTemplate(tc.value); ok != tc.valid {
				t.Fatalf("valid=%v, want %v", ok, tc.valid)
			}
		})
	}
}

const externalTestIcon = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l1sAAAAASUVORK5CYII="

const externalTestSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><title>图标</title><circle cx="12" cy="12" r="10" fill="red"/></svg>`

func TestExternalLinkConfigPersistence(t *testing.T) {
	deps := newTestDependencies()
	testAuthService(deps, t)
	router := gin.New()
	RegisterRoutes(router)
	request := func(method, body string, status int) map[string]string {
		t.Helper()
		req := httptest.NewRequest(method, "/config", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("status=%d body=%s", response.Code, response.Body)
		}
		var result map[string]string
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	config := externalLinksConfig{Version: 2,
		Sites: []externalLinkSite{
			{ID: "javlibrary", Builtin: "javlibrary"},
			{ID: "javbus", Builtin: "javbus", Mirror: " https://mirror.example/ "},
			{ID: "javdb", Builtin: "javdb"},
			{ID: "javmenu", Builtin: "javmenu"},
			{ID: "missav", Builtin: "missav"},
			{ID: "avsox", Builtin: "avsox"},
			{ID: "one", Name: " Example ", Template: "https://example.com/?q={code}", Icon: externalTestIcon},
		},
		Groups: map[string][]string{"censored": {"javbus", "one"}, "uncensored": {"one", "javbus"}},
	}
	raw, _ := json.Marshal(map[string]any{"jav_external_links": config})
	saved := request(http.MethodPatch, string(raw), http.StatusOK)["jav_external_links"]
	var got externalLinksConfig
	if err := json.Unmarshal([]byte(saved), &got); err != nil {
		t.Fatal(err)
	}
	if got.Sites[1].Mirror != "https://mirror.example" || got.Sites[6].Name != "Example" || got.Sites[6].Icon != externalTestIcon || got.Groups["uncensored"][0] != "one" {
		t.Fatalf("unexpected config: %s", saved)
	}

	if loaded := request(http.MethodGet, "", http.StatusOK)["jav_external_links"]; loaded != saved {
		t.Fatal("settings did not survive a fresh read")
	}
	config.Sites[6].Icon = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(externalTestSVG))
	raw, _ = json.Marshal(map[string]any{"jav_external_links": config})
	saved = request(http.MethodPatch, string(raw), http.StatusOK)["jav_external_links"]
	if loaded := request(http.MethodGet, "", http.StatusOK)["jav_external_links"]; loaded != saved {
		t.Fatal("SVG icon did not survive a fresh read")
	}
	if err := json.Unmarshal([]byte(saved), &got); err != nil || got.Sites[6].Icon != config.Sites[6].Icon {
		t.Fatal("SVG icon changed during persistence")
	}
	for _, mutate := range []func(*externalLinksConfig){
		func(c *externalLinksConfig) { c.Version = 1 },
		func(c *externalLinksConfig) { delete(c.Groups, "uncensored") },
		func(c *externalLinksConfig) { c.Groups["censored"] = []string{"missing"} },
		func(c *externalLinksConfig) { c.Groups["censored"] = []string{"one", "one"} },
		func(c *externalLinksConfig) { c.Sites[1].Mirror = "https://example.com/path" },
		func(c *externalLinksConfig) { c.Sites[1].Template = "https://example.com/{code}" },
		func(c *externalLinksConfig) { c.Sites[1].Builtin = "unknown" },
		func(c *externalLinksConfig) { c.Sites[6].Template = "javascript:alert('{code}')" },
		func(c *externalLinksConfig) { c.Sites[6].Icon = "data:image/png;base64,PGh0bWw+" },
		func(c *externalLinksConfig) { c.Sites[6].Name = " " },
		func(c *externalLinksConfig) { c.Sites = append(c.Sites, c.Sites[6]) },
		func(c *externalLinksConfig) { c.Sites = c.Sites[:6] }, // Reject dangling references.
		func(c *externalLinksConfig) { c.Sites = c.Sites[1:] }, // Preserve default definitions.

	} {
		var invalid externalLinksConfig
		_ = json.Unmarshal([]byte(saved), &invalid)
		mutate(&invalid)
		body, _ := json.Marshal(map[string]any{"jav_external_links": invalid, "initial_view_mode": "jav"})
		request(http.MethodPatch, string(body), http.StatusBadRequest)
		if loaded := request(http.MethodGet, "", http.StatusOK)["jav_external_links"]; loaded != saved {
			t.Fatal("invalid update changed persisted settings")
		}
	}
	// Empty categories are intentional and do not restore defaults on the server.
	config.Groups = map[string][]string{"censored": {}, "uncensored": {}}
	config.Sites = config.Sites[:6]
	raw, _ = json.Marshal(map[string]any{"jav_external_links": config})
	request(http.MethodPatch, string(raw), http.StatusOK)

}

func TestExternalIconValidation(t *testing.T) {
	for _, value := range []string{"", externalTestIcon} {
		if !validExternalIcon(value) {
			t.Fatal("valid icon rejected")
		}
	}
	for _, value := range []string{
		"https://example.com/icon.png",
		"data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg/>`)),
		"data:image/png;base64,invalid",
		"data:image/png;base64," + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0}, maxExternalIconBytes+1)),
		strings.Replace(externalTestIcon, "image/png", "image/jpeg", 1),
	} {
		if validExternalIcon(value) {
			t.Fatal("invalid icon accepted")
		}
	}
}

func TestExternalSVGValidation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		data  string
		valid bool
	}{
		{"vector", externalTestSVG, true},
		{"maximum size", externalTestSVG + strings.Repeat(" ", maxExternalIconBytes-len(externalTestSVG)), true},
		{"declaration and comment", `<?xml version="1.0" encoding="UTF-8"?><!-- exported icon -->` + externalTestSVG, true},
		{"utf8 BOM", "\ufeff" + externalTestSVG, true},
		{"doctype", `<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">` + externalTestSVG, true},
		{"prefixed namespace", `<s:svg xmlns:s="http://www.w3.org/2000/svg"><s:path d="M0 0h24v24z"/></s:svg>`, true},
		{"empty", "", false},
		{"html", `<html><svg xmlns="http://www.w3.org/2000/svg"/></html>`, false},
		{"missing namespace", `<svg/>`, false},
		{"wrong namespace", `<svg xmlns="http://www.w3.org/1999/xhtml"/>`, false},
		{"incomplete", `<svg xmlns="http://www.w3.org/2000/svg"><path>`, false},
		{"multiple roots", externalTestSVG + externalTestSVG, false},
		{"trailing text", externalTestSVG + "invalid", false},
		{"oversized", externalTestSVG + strings.Repeat(" ", maxExternalIconBytes), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			icon := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(tc.data))
			if valid := validExternalIcon(icon); valid != tc.valid {
				t.Fatalf("valid=%v, want %v", valid, tc.valid)
			}
		})
	}
	if validExternalIcon(strings.Replace(externalTestIcon, "image/png", "image/svg+xml", 1)) {
		t.Fatal("PNG mislabeled as SVG accepted")
	}
}
