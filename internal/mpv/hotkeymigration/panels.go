// Package hotkeymigration upgrades stored shortcuts in both server and client settings.
package hotkeymigration

import (
	"encoding/json"
	"strings"
)

// AddPanelBindings adds the four panel shortcuts without overriding occupied keys.
func AddPanelBindings(raw string) string {
	var items []map[string]any
	if json.Unmarshal([]byte(raw), &items) != nil || items == nil {
		return raw
	}
	if len(items) == 0 {
		// Before panel shortcuts, an empty list requested the built-in defaults.
		return ""
	}
	panels := []struct{ key, action string }{
		{"1", "toggle-playlist"}, {"2", "toggle-screenshots"},
		{"3", "previous-screenshot"}, {"4", "next-screenshot"},
	}
	used := make(map[string]bool)
	for _, item := range items {
		key, ok := item["key"].(string)
		if !ok {
			return raw
		}
		used[strings.TrimSpace(key)] = true
	}
	for _, panel := range panels {
		if !used[panel.key] {
			items = append(items, map[string]any{"key": panel.key, "action": panel.action, "amount": 0})
		}
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		return raw
	}
	return string(encoded)
}
