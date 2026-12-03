package storage

import (
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// dsnPragmas enables busy_timeout for concurrent worker/HTTP writes and WAL so
// readers do not block the writer. The pool stays unlimited because a single
// connection would deadlock a transaction that issues another query on *gorm.DB.
const dsnPragmas = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

// Open returns a database handle for dbPath and creates its directory when needed.
// The caller owns the handle; this package keeps no process-level state.
func Open(dbPath string) (*gorm.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, err
	}
	return gorm.Open(sqlite.Open(dbPath+dsnPragmas), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
}
