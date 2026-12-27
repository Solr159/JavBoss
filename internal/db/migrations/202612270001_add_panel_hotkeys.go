package migrations

import (
	"context"
	"database/sql"

	"javboss/internal/mpv/hotkeymigration"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612270001_add_panel_hotkeys.go", addPanelHotkeys, irreversibleMigration)
}

func addPanelHotkeys(ctx context.Context, tx *sql.Tx) error {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT value FROM config WHERE key = 'player_hotkeys' AND value IS NOT NULL`).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	updated := hotkeymigration.AddPanelBindings(raw)
	if updated == raw {
		return nil
	}
	return execDB(ctx, tx, "UPDATE config SET value = ?, updated_at = CURRENT_TIMESTAMP WHERE key = 'player_hotkeys'", updated)
}
