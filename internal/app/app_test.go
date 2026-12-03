package app

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
)

func TestAppWiresOneInstanceEach(t *testing.T) {
	db := testdb.New(t)

	a := New(db)
	if a.DB != db {
		t.Error("App must hold the db it was given")
	}
	for name, svc := range map[string]any{
		"Category": a.Category,
		"Tag":      a.Tag,
		"Config":   a.Config,
		"File":     a.File,
		"Search":   a.Search,
		"Export":   a.Export,
		"AI":       a.AI,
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

func TestAppRegistriesAreIsolated(t *testing.T) {
	db := testdb.New(t)
	a := New(db)
	b := New(db)
	if a.Registry == b.Registry {
		t.Fatal("two Apps share one schema registry")
	}
	if a.Registry.BlockOf("scan") == nil || a.Registry.BlockOf("ai") == nil {
		t.Fatal("App registry is missing the scan/ai blocks")
	}
	a.Registry.RegisterBlockForTest(t, configschema.ConfigBlockDescriptor{
		ID:    "app_only_block",
		Title: "仅 A 可见",
		Order: 999,
	})
	if b.Registry.BlockOf("app_only_block") != nil {
		t.Fatal("block registered on App A leaked into App B")
	}
}
