package testdb

import (
	"strings"
	"sync"
	"testing"
)

// Fixture keys values by test name so helpers that only carry *testing.T can
// resolve their own handle: Get walks a subtest name up to the nearest
// ancestor that registered, and each entry deregisters on test cleanup.
type Fixture[T any] struct{ m sync.Map }

func (f *Fixture[T]) Put(t *testing.T, v T) {
	t.Helper()
	f.m.Store(t.Name(), v)
	t.Cleanup(func() { f.m.Delete(t.Name()) })
}

func (f *Fixture[T]) Get(t *testing.T, absentMsg string) T {
	t.Helper()
	var zero T
	for name := t.Name(); name != ""; {
		if v, ok := f.m.Load(name); ok {
			return v.(T)
		}
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[:i]
		} else {
			break
		}
	}
	t.Fatal(absentMsg)
	return zero
}
