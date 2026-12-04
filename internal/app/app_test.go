package app

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
)

func TestAppWiresOneInstanceEach(t *testing.T) {
	db := testdb.New(t)

	a := New(db)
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

// Boot is the best-effort startup sequence (migration → seed → repair). Two
// runs over one fresh database must land exactly where one run lands: every
// registered key seeded once, the fixed-point default in place, and each
// data-migration marker written exactly once.
func TestBootIdempotent(t *testing.T) {
	db := testdb.New(t)
	a := New(db)

	for i := 0; i < 2; i++ {
		a.Boot("")
	}

	boxes := a.Registry.All()
	if len(boxes) == 0 {
		t.Fatal("schema block registry is empty — nothing to assert")
	}
	for _, box := range boxes {
		var count int64
		if err := db.Model(&model.Config{}).Where("config_name = ?", box.Key).Count(&count).Error; err != nil {
			t.Fatalf("count %s: %v", box.Key, err)
		}
		if count != 1 {
			t.Errorf("config %s has %d rows after two Boot runs, want exactly 1", box.Key, count)
		}
	}

	var frame model.Config
	if err := db.Where("config_name = ?", "ai_frame_interval").First(&frame).Error; err != nil {
		t.Fatalf("read ai_frame_interval: %v", err)
	}
	if frame.ConfigValue != "10" {
		t.Errorf("ai_frame_interval = %q, want %q", frame.ConfigValue, "10")
	}

	for _, id := range []string{"ai_frame_interval_fixedpoint_v1", "file_type_mime_repair_v1"} {
		var count int64
		if err := db.Model(&model.DataMigration{}).Where("id = ?", id).Count(&count).Error; err != nil {
			t.Fatalf("count migration %s: %v", id, err)
		}
		if count != 1 {
			t.Errorf("data_migrations %s has %d rows after two Boot runs, want exactly 1", id, count)
		}
	}
}
