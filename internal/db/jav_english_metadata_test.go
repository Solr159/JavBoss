package db

import (
	"context"
	"testing"

	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/models"
)

func TestEnglishJavMetadataCannotBePersisted(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()

	for _, provider := range []metadata.Provider{metadata.ProviderJavDatabase, metadata.ProviderThePornDB} {
		if _, err := deps.store.SaveJavInfo(ctx, &metadata.JavInfo{
			Code:     "EN-ONLY-001",
			Title:    "English title",
			Series:   "English series",
			Actors:   []string{"English Idol"},
			Tags:     []string{"English Tag"},
			Provider: provider,
		}); err == nil {
			t.Fatalf("SaveJavInfo accepted provider %s", provider.String())
		}
	}

	var count int64
	if err := db.Model(&models.Jav{}).Where("code = ?", "EN-ONLY-001").Count(&count).Error; err != nil {
		t.Fatalf("count English JAV rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("English JAV row was persisted: count=%d", count)
	}
}
