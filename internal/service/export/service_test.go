package export_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoExport "github.com/XingfenD/tag_file/internal/repository/export"
	"github.com/XingfenD/tag_file/internal/service/export"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func TestExportToSQLEscapesStringValues(t *testing.T) {
	db := testdb.New(t)
	if err := db.Create(&model.Config{ConfigName: "quote_key", ConfigValue: "O'Reilly"}).Error; err != nil {
		t.Fatalf("seed config: %v", err)
	}

	var buf bytes.Buffer
	svc := export.NewService(repoExport.NewRepository(db))
	if err := svc.ExportToSQL(&buf); err != nil {
		t.Fatalf("ExportToSQL: %v", err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "BEGIN TRANSACTION;") {
		t.Fatalf("export does not start a transaction: %q", out[:min(len(out), 40)])
	}
	if !strings.HasSuffix(out, "COMMIT;\n") {
		t.Fatalf("export does not commit: %q", out[max(0, len(out)-40):])
	}
	if !strings.Contains(out, "O''Reilly") {
		t.Fatalf("single quote was not escaped in: %s", out)
	}
	if !strings.Contains(out, `INSERT INTO "config"`) {
		t.Fatalf("table name is not quoted as a SQLite identifier: %s", out)
	}
}
