package db

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"javboss/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// IsEnglishStudioName accepts names with at least one letter and only Latin-script letters.
func IsEnglishStudioName(name string) bool {
	hasLetter := false
	for _, r := range strings.TrimSpace(name) {
		if unicode.IsLetter(r) {
			if !unicode.In(r, unicode.Latin) {
				return false
			}
			hasLetter = true
		}
	}
	return hasLetter
}

// ReconcileJavStudioNames only fills a missing movie link. Providers cannot
// rename studios, create aliases or merge records shared by other movies.
func (store *Store) ReconcileJavStudioNames(ctx context.Context, expected JavEnrichmentItem, names []string) (bool, error) {
	if expected.ID <= 0 {
		return false, fmt.Errorf("jav id must be positive")
	}
	if expected.StudioID != nil {
		return false, nil
	}
	var candidates []string
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name != "" && !slices.Contains(candidates, name) {
			candidates = append(candidates, name)
		}
	}
	if len(candidates) == 0 {
		return false, nil
	}
	var updated bool
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item models.Jav
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "code", "release_unix", "studio_id").First(&item, expected.ID).Error; err != nil {
			return fmt.Errorf("load jav for studio enrichment: %w", err)
		}
		if item.StudioID != nil || !expected.sameMovie(&item) {
			return nil
		}

		name, err := selectStudioNameTx(tx, candidates)
		if err != nil || name == "" {
			return err
		}
		studio, err := ensureStudioTx(tx, name)
		if err != nil {
			return err
		}
		result := tx.Model(&models.Jav{}).Where("id = ? AND studio_id IS NULL", item.ID).Update("studio_id", studio.ID)
		if result.Error != nil {
			return fmt.Errorf("set missing jav studio: %w", result.Error)
		}
		updated = result.RowsAffected > 0
		return nil
	})
	return updated, err
}

// selectStudioNameTx accepts one distinct name per language group. Two names
// in the same group must already identify the same studio through manual aliases.
func selectStudioNameTx(tx *gorm.DB, names []string) (string, error) {
	var english, local string
	for _, name := range names {
		choice := &local
		if IsEnglishStudioName(name) {
			choice = &english
		}
		if *choice == "" {
			*choice = name
			continue
		}
		first, err := findJavStudioByNameOrAliasTx(tx, *choice)
		if err != nil || first == nil {
			return "", err
		}
		other, err := findJavStudioByNameOrAliasTx(tx, name)
		if err != nil {
			return "", err
		}
		if other == nil || first.ID != other.ID {
			return "", nil
		}
	}
	if english != "" {
		return english, nil
	}
	return local, nil
}
