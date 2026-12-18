package testdb

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// QueryCounter records how many SQL statements GORM executes. Tests use it to
// pin deterministic query counts; timing belongs to benchmarks, not assertions.
type QueryCounter struct {
	count int
}

func (c *QueryCounter) LogMode(logger.LogLevel) logger.Interface { return c }
func (c *QueryCounter) Info(context.Context, string, ...any)     {}
func (c *QueryCounter) Warn(context.Context, string, ...any)     {}
func (c *QueryCounter) Error(context.Context, string, ...any)    {}

func (c *QueryCounter) Trace(context.Context, time.Time, func() (string, int64), error) {
	c.count++
}

func (c *QueryCounter) Count() int { return c.count }
func (c *QueryCounter) Reset()     { c.count = 0 }

// WatchQueries attaches a counter to db for the rest of the test.
func WatchQueries(t *testing.T, db *gorm.DB) *QueryCounter {
	t.Helper()
	counter := &QueryCounter{}
	db.Logger = counter
	return counter
}
