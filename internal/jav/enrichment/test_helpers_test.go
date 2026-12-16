package enrichment

import (
	"path/filepath"
	"testing"

	"javboss/internal/db"

	"gorm.io/gorm"
)

func openEnrichmentTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb, err := db.Open(filepath.Join(t.TempDir(), "enrichment.db"))
	if err != nil {
		t.Fatal(err)
	}

	prev := db.SetDefault(db.NewStore(gdb))

	t.Cleanup(func() {
		db.SetDefault(prev)
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return gdb
}
