package testdb

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// SQLWatch counts and remembers statements whose SQL contains a substring,
// installed as a test-scoped GORM logger that restores itself on cleanup.
type SQLWatch struct {
	mu    sync.Mutex
	count int
	last  string
}

// Count returns how many matching statements ran so far.
func (w *SQLWatch) Count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.count
}

// Last returns the SQL text of the most recent matching statement.
func (w *SQLWatch) Last() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

// WatchSQL routes db's statement log through a watcher filtered by substr and
// restores the previous logger when the test ends. Watches stack: a second
// call keeps the first one counting, so one test can pin two statement kinds.
func WatchSQL(t *testing.T, db *gorm.DB, substr string) *SQLWatch {
	t.Helper()
	w := &SQLWatch{}
	previous := db.Logger
	db.Logger = &watchLogger{Interface: previous, substr: substr, w: w}
	t.Cleanup(func() { db.Logger = previous })
	return w
}

type watchLogger struct {
	logger.Interface
	substr string
	w      *SQLWatch
}

func (l *watchLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if sql, _ := fc(); strings.Contains(sql, l.substr) {
		l.w.mu.Lock()
		l.w.count++
		l.w.last = sql
		l.w.mu.Unlock()
	}
	l.Interface.Trace(ctx, begin, fc, err)
}
