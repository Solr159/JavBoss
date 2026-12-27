package migrations

import (
	"database/sql"
	"encoding/json"
	"testing"
)

func TestAddPanelHotkeys(t *testing.T) {
	const seek = `[{"key":"1","action":"seek","amount":10}]`
	for _, tc := range []struct {
		name, raw string
	}{
		{"numeric seek", seek},
		{"legacy empty", "[]"},
		{"invalid", "broken"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			database, err := sql.Open("sqlite3", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer database.Close()
			tx, err := database.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.Exec("CREATE TABLE config (key text PRIMARY KEY, value text, updated_at datetime)"); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec("INSERT INTO config(key,value) VALUES ('player_hotkeys',?)", tc.raw); err != nil {
				t.Fatal(err)
			}
			if err := addPanelHotkeys(t.Context(), tx); err != nil {
				t.Fatal(err)
			}
			var got string
			if err := tx.QueryRow("SELECT value FROM config WHERE key='player_hotkeys'").Scan(&got); err != nil {
				t.Fatal(err)
			}
			if tc.raw == seek {
				var bindings []struct {
					Key, Action string
					Amount      int
				}
				if err := json.Unmarshal([]byte(got), &bindings); err != nil {
					t.Fatal(err)
				}
				if len(bindings) != 4 || bindings[0].Key != "1" || bindings[0].Action != "seek" || bindings[0].Amount != 10 || bindings[1].Action != "toggle-screenshots" || bindings[2].Action != "previous-screenshot" || bindings[3].Action != "next-screenshot" {
					t.Fatalf("unexpected bindings: %s", got)
				}
				return
			}
			want := tc.raw
			if tc.raw == "[]" {
				want = ""
			}
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}
