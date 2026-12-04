package export

import (
	"fmt"
	"io"
	"strings"
	"time"

	repoExport "github.com/XingfenD/tag_file/internal/repository/export"
)

type Service struct {
	repo *repoExport.Repository
}

func NewService(repo *repoExport.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ExportToSQL(w io.Writer) error {
	return s.repo.WithSnapshot(func(repo *repoExport.Repository) error {
		if _, err := io.WriteString(w, "BEGIN TRANSACTION;\n\n"); err != nil {
			return err
		}

		tables, err := repo.TableNames()
		if err != nil {
			return fmt.Errorf("读取表列表失败: %w", err)
		}

		for _, name := range tables {
			ddl, err := repo.CreateTableSQL(name)
			if err != nil {
				return err
			}
			if ddl != "" {
				if _, err := io.WriteString(w, ddl+";\n\n"); err != nil {
					return err
				}
			}
			colList := ""
			if err := repo.DumpTableRows(name, func(cols []string, vals []any) error {
				if colList == "" {
					colList = strings.Join(quoteCols(cols), ", ")
				}
				_, err := io.WriteString(w, formatInsert(name, colList, vals))
				return err
			}); err != nil {
				return err
			}
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}

		_, err = io.WriteString(w, "COMMIT;\n")
		return err
	})
}

func formatInsert(table, colList string, vals []any) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = formatValue(v)
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);\n", repoExport.QuoteIdent(table), colList, strings.Join(parts, ", "))
}

func formatValue(v any) string {
	switch t := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return escapeString(string(t))
	case string:
		return escapeString(t)
	case int64:
		return fmt.Sprintf("%d", t)
	case float64:
		return fmt.Sprintf("%g", t)
	case time.Time:
		return escapeString(t.Format(time.RFC3339Nano))
	default:
		return escapeString(fmt.Sprintf("%v", t))
	}
}

func escapeString(s string) string {
	s = strings.ReplaceAll(s, "'", "''")
	return "'" + s + "'"
}

func quoteCols(cols []string) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = repoExport.QuoteIdent(c)
	}
	return out
}
