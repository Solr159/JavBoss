package directory

import (
	"context"
	"fmt"
	"os"

	"javboss/internal/db"
	"javboss/internal/models"
	"javboss/internal/util"
)

// RefreshDirectoryAvailability checks only the root path, without scanning files.
// Deleted directories are ignored; scan and visibility settings do not affect this check.
func RefreshDirectoryAvailability(ctx context.Context, store *db.Store, dir models.Directory) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if dir.IsDelete {
		return nil
	}
	info, err := os.Stat(dir.Path)
	if err != nil && !util.IsPathUnavailable(err) {
		return fmt.Errorf("stat directory %s: %w", dir.Path, err)
	}
	missing := err != nil || !info.IsDir()
	if missing == dir.Missing {
		return nil
	}
	return store.SetDirectoryMissing(ctx, dir.ID, missing)
}
