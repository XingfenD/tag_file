package storage

import (
	"log"
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var db *gorm.DB

// dsnPragmas enables busy_timeout for concurrent worker/HTTP writes and WAL so
// readers do not block the writer. The pool stays unlimited because a single
// connection would deadlock a transaction that issues another query on *gorm.DB.
const dsnPragmas = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

func Open(dbPath string) (*gorm.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, err
	}
	return gorm.Open(sqlite.Open(dbPath+dsnPragmas), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
}

func InitDB(dbPath string) error {
	// Open the directory before the global is set, so a failed Open leaves no half-assigned handle.
	opened, err := Open(dbPath)
	if err != nil {
		return err
	}
	db = opened
	log.Println("Database initialized successfully")
	return nil
}

func GetDB() *gorm.DB {
	return db
}
