package testdb

import (
	"fmt"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

// SeedTagForest inserts n tags across ten categories in a bounded-depth forest
// and returns every tag id. It batches writes so benchmark setup stays fast at
// 100k rows.
func SeedTagForest(tb testing.TB, db *gorm.DB, n int) []uint {
	tb.Helper()
	cats := make([]model.TagCategory, 10)
	for i := range cats {
		cats[i] = model.TagCategory{CategoryName: fmt.Sprintf("c%d", i)}
	}
	if err := db.Create(&cats).Error; err != nil {
		tb.Fatalf("seed categories: %v", err)
	}
	if n <= 0 {
		return nil
	}

	rootCount := n / 100
	if rootCount < 1 {
		rootCount = 1
	}
	if rootCount > n {
		rootCount = n
	}
	roots := make([]model.Tag, rootCount)
	for i := range roots {
		roots[i] = model.Tag{CategoryID: cats[i%len(cats)].CategoryID, TagName: fmt.Sprintf("tag-root-%d", i)}
	}
	batched := func(tags []model.Tag) {
		tb.Helper()
		if err := db.CreateInBatches(&tags, 1000).Error; err != nil {
			tb.Fatalf("seed tags: %v", err)
		}
	}
	batched(roots)

	level1Count := n / 10
	if level1Count < 0 {
		level1Count = 0
	}
	if level1Count > n-len(roots) {
		level1Count = n - len(roots)
	}
	var level1 []model.Tag
	for i := 0; i < level1Count; i++ {
		parent := roots[i%len(roots)]
		level1 = append(level1, model.Tag{
			CategoryID: parent.CategoryID,
			TagName:    fmt.Sprintf("tag-mid-%d", i),
			ParentID:   &parent.TagID,
		})
	}
	if len(level1) > 0 {
		batched(level1)
	}

	rest := n - len(roots) - len(level1)
	if rest > 0 {
		level2 := make([]model.Tag, rest)
		for i := range level2 {
			var parent model.Tag
			if len(level1) > 0 {
				parent = level1[i%len(level1)]
			} else {
				parent = roots[i%len(roots)]
			}
			level2[i] = model.Tag{
				CategoryID: parent.CategoryID,
				TagName:    fmt.Sprintf("tag-leaf-%d", i),
				ParentID:   &parent.TagID,
			}
		}
		batched(level2)
	}

	ids := make([]uint, 0, n)
	if err := db.Model(&model.Tag{}).Order("tag_id").Pluck("tag_id", &ids).Error; err != nil {
		tb.Fatalf("seed ids: %v", err)
	}
	return ids
}
