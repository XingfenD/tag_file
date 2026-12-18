package tag_test

import (
	"fmt"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/testdb"
)

var benchSizes = []int{100, 1_000, 10_000, 100_000}

func BenchmarkTagPathsByIDs(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			db := testdb.New(b)
			a := app.New(db)
			ids := testdb.SeedTagForest(b, db, n)
			sample := sampleIDs(ids, 1000)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := a.Tag.TagPathsByIDs(sample); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkListTagTree(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			db := testdb.New(b)
			a := app.New(db)
			testdb.SeedTagForest(b, db, n)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := a.Tag.ListTagTree(0); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkListTagsPaged(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			db := testdb.New(b)
			a := app.New(db)
			testdb.SeedTagForest(b, db, n)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, _, err := a.Tag.ListTagsByCategoryID(0, 0, 50); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkSearchTagsPaged(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			db := testdb.New(b)
			a := app.New(db)
			testdb.SeedTagForest(b, db, n)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, _, err := a.Tag.SearchTagsByCategoryID(0, "tag-leaf", 0, 50); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func sampleIDs(ids []uint, limit int) []uint {
	if len(ids) <= limit {
		return ids
	}
	step := len(ids) / limit
	out := make([]uint, 0, limit)
	for i := 0; i < len(ids) && len(out) < limit; i += step {
		out = append(out, ids[i])
	}
	return out
}
