package app

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/testdb"
)

func TestAppWiresOneInstanceEach(t *testing.T) {
	db := testdb.New(t)

	a := New(db)
	if a.DB != db {
		t.Error("App must hold the db it was given")
	}
	for name, svc := range map[string]any{
		"Category":     a.Category,
		"Tag":          a.Tag,
		"Config":       a.Config,
		"File":         a.File,
		"TagGroup":     a.TagGroup,
		"Search":       a.Search,
		"Export":       a.Export,
		"AI":           a.AI,
		"AIRepo":       a.AIRepo,
		"CategoryRepo": a.CategoryRepo,
		"ConfigRepo":   a.ConfigRepo,
		"FileRepo":     a.FileRepo,
		"TagRepo":      a.TagRepo,
		"TagGroupRepo": a.TagGroupRepo,
	} {
		if svc == nil {
			t.Errorf("field %s is nil", name)
		}
	}

	// No hidden singleton: a second wiring over the same db is a distinct graph.
	b := New(db)
	if a.Category == b.Category || a.AI == b.AI {
		t.Error("New must build a fresh graph, not return cached singletons")
	}
}
