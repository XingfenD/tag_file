package export_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoExport "github.com/XingfenD/tag_file/internal/repository/export"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func TestRepositoryReadsSchemaAndRows(t *testing.T) {
	db := testdb.New(t)
	if err := db.Create(&model.Config{ConfigName: "quote_key", ConfigValue: "O'Reilly"}).Error; err != nil {
		t.Fatalf("seed config: %v", err)
	}
	repo := repoExport.NewRepository(db)

	tables, err := repo.TableNames()
	if err != nil {
		t.Fatalf("TableNames: %v", err)
	}
	found := false
	for _, name := range tables {
		if name == "config" {
			found = true
		}
		if strings.HasPrefix(name, "sqlite_") {
			t.Fatalf("TableNames leaked internal table %q", name)
		}
	}
	if !found {
		t.Fatalf("TableNames = %v, want config", tables)
	}

	ddl, err := repo.CreateTableSQL("config")
	if err != nil {
		t.Fatalf("CreateTableSQL: %v", err)
	}
	if !strings.Contains(ddl, "CREATE TABLE") {
		t.Fatalf("CreateTableSQL = %q, want a CREATE TABLE statement", ddl)
	}

	var values []string
	if err := repo.DumpTableRows("config", func(cols []string, vals []any) error {
		for i, col := range cols {
			if col == "config_value" {
				values = append(values, fmt.Sprint(vals[i]))
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("DumpTableRows: %v", err)
	}
	if len(values) != 1 || values[0] != "O'Reilly" {
		t.Fatalf("dumped config_value = %v, want [O'Reilly]", values)
	}
}

func TestQuoteIdentDoublesEmbeddedQuotes(t *testing.T) {
	if got, want := repoExport.QuoteIdent(`a"b`), `"a""b"`; got != want {
		t.Fatalf("QuoteIdent = %s, want %s", got, want)
	}
}
