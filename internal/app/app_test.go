package app

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
)

func TestAppRegistriesAreIsolated(t *testing.T) {
	db := testdb.New(t)
	a := New(db, WithSchemaBlocks(configschema.ConfigBlockDescriptor{
		ID:    "app_only_block",
		Title: "仅 A 可见",
		Order: 999,
	}))
	b := New(db)
	if a.Registry == b.Registry {
		t.Fatal("two Apps share one schema registry")
	}
	if a.Registry.BlockOf("scan") == nil || a.Registry.BlockOf("ai") == nil {
		t.Fatal("App registry is missing the scan/ai blocks")
	}
	if a.Registry.BlockOf("app_only_block") == nil {
		t.Fatal("WithSchemaBlocks did not register the fixture block")
	}
	if b.Registry.BlockOf("app_only_block") != nil {
		t.Fatal("block registered on App A leaked into App B")
	}
}
