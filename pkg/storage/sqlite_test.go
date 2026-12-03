package storage

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"
)

// testTask mirrors the shape these tests exercise — an ID, a foreign key and
// two mutable text columns — without importing internal/model: packages under
// pkg/ must stay independent of the application's model layer.
type testTask struct {
	ID     uint `gorm:"primaryKey"`
	FileID uint
	Status string
	Error  string
}

// openTestDB opens a throwaway database and migrates the table the tests below
// write. The caller receives the handle directly; the package owns no global.
func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := Open(t.TempDir() + "/contention.db")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&testTask{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

// The recognition worker is the first background DB writer this app has: it updates
// task rows and inserts suggestions while an HTTP handler tags a file or edits the
// library. SQLite serialises writers, and a writer that loses that race is handed
// "database is locked" unless it is told to wait first — which is the fact the worker's
// claim-retry timer exists to survive.
func TestConcurrentWritersDoNotSurfaceLocked(t *testing.T) {
	db := openTestDB(t)

	const writers = 8
	const rounds = 25

	var wg sync.WaitGroup
	errs := make(chan error, writers*rounds*2)

	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				task := &testTask{FileID: uint(w*1000 + i), Status: "queued"}
				if err := db.Create(task).Error; err != nil {
					errs <- fmt.Errorf("create: %w", err)
					continue
				}
				// Two statements inside one transaction, because the interesting case
				// is a write lock taken by a session that already holds the connection.
				if err := db.Transaction(func(tx *gorm.DB) error {
					if err := tx.Model(task).Update("status", "running").Error; err != nil {
						return err
					}
					return tx.Model(task).Update("error", fmt.Sprintf("round %d", i)).Error
				}); err != nil {
					errs <- fmt.Errorf("transaction: %w", err)
				}
			}
		}(w)
	}

	// Readers alongside: a reader that upgrades to a write is the case a busy timeout
	// is known not to rescue, so it belongs in the test rather than behind it.
	var readers sync.WaitGroup
	for r := 0; r < 4; r++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for i := 0; i < rounds; i++ {
				var tasks []testTask
				if err := db.Find(&tasks).Error; err != nil {
					errs <- fmt.Errorf("read: %w", err)
				}
			}
		}()
	}

	wg.Wait()
	readers.Wait()
	close(errs)

	for err := range errs {
		if text := err.Error(); strings.Contains(text, "locked") || strings.Contains(text, "BUSY") {
			t.Errorf("并发写入撞出锁冲突: %v", err)
		} else {
			t.Errorf("并发写入报错(不是锁冲突, 但同样不该发生): %v", err)
		}
	}
}

// TestBusyTimeoutIsConfigured states the wait on the DSN instead of relying on the
// driver's own default: the timeout has to be in force for the worker's writes, and a
// connection-level pragma is invisible to every caller above this package.
func TestBusyTimeoutIsConfigured(t *testing.T) {
	db := openTestDB(t)

	var timeout int
	if err := db.Raw("PRAGMA busy_timeout").Scan(&timeout).Error; err != nil {
		t.Fatalf("read busy_timeout: %v", err)
	}
	if timeout != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", timeout)
	}
}

// TestOpen_EnablesWAL pins the journal mode of every disk database: readers do
// not block the recognition worker's writes in WAL, and the mode is a property
// of the file, so it must hold for a freshly opened one.
func TestOpen_EnablesWAL(t *testing.T) {
	db, err := Open(t.TempDir() + "/wal.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("raw handle: %v", err)
	}
	defer sqlDB.Close()

	var mode string
	if err := db.Raw("PRAGMA journal_mode").Scan(&mode).Error; err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want %q", mode, "wal")
	}
}
