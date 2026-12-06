package export

import (
	"database/sql"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Repository reads the SQLite schema and rows needed by the SQL exporter.
type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// WithSnapshot runs fn against one read-only transaction, so the table list,
// DDL and rows all come from the same consistent view.
func (r *Repository) WithSnapshot(fn func(*Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return fn(NewRepository(tx))
	}, &sql.TxOptions{ReadOnly: true})
}

// TableNames lists user tables, excluding SQLite's internal tables.
func (r *Repository) TableNames() ([]string, error) {
	var tables []string
	err := r.db.Raw("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name").
		Scan(&tables).Error
	if err != nil {
		return nil, err
	}
	return tables, nil
}

// CreateTableSQL returns the CREATE TABLE statement stored in sqlite_master.
func (r *Repository) CreateTableSQL(name string) (string, error) {
	var ddl sql.NullString
	err := r.db.Raw("SELECT sql FROM sqlite_master WHERE type='table' AND name = ?", name).Row().Scan(&ddl)
	if err != nil {
		return "", fmt.Errorf("读取表结构失败 %s: %w", name, err)
	}
	if !ddl.Valid {
		return "", nil
	}
	return ddl.String, nil
}

// DumpTableRows streams every row of one table to fn with its column list.
func (r *Repository) DumpTableRows(name string, fn func(cols []string, vals []any) error) error {
	rows, err := r.db.Raw("SELECT * FROM " + QuoteIdent(name)).Rows()
	if err != nil {
		return fmt.Errorf("查询表 %s 失败: %w", name, err)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		if err := fn(cols, vals); err != nil {
			return err
		}
	}
	return rows.Err()
}

// QuoteIdent quotes a SQLite identifier by doubling embedded quotes.
func QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
