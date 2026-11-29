package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/config/schema"
	"github.com/XingfenD/tag_file/internal/testdb"
)

// Boot is the best-effort startup sequence (migration → seed → repair). Two
// runs over one fresh database must land exactly where one run lands: every
// registered key seeded once, the fixed-point default in place, the migration
// ledger holding the ID exactly once.
func TestBootIdempotent(t *testing.T) {
	db := testdb.New(t)
	a := New(db)
	ledger := filepath.Join(t.TempDir(), "config_migrations")

	for i := 0; i < 2; i++ {
		a.Boot(ledger)
	}

	boxes := schema.All()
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

	data, err := os.ReadFile(ledger)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	var ids []string
	for _, line := range strings.Split(string(data), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) != 1 {
		t.Errorf("ledger holds %d entries after two Boot runs, want exactly 1: %v", len(ids), ids)
	}
}
