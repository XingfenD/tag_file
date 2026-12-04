package serr

import (
	"errors"
	"fmt"
	"testing"
)

func TestOnCreateRace(t *testing.T) {
	createErr := errors.New("constraint violated")
	conflict := Conflictf("已存在")
	wrap := func(err error) error { return fmt.Errorf("创建失败: %w", err) }

	if got := OnCreateRace(func() (bool, error) { return true, nil }, conflict, createErr, wrap); !errors.Is(got, Conflict) {
		t.Errorf("row found: got %v, want the conflict error", got)
	}
	if got := OnCreateRace(func() (bool, error) { return false, nil }, conflict, createErr, wrap); !errors.Is(got, createErr) {
		t.Errorf("row absent: got %v, want the wrapped create error", got)
	}
	if got := OnCreateRace(func() (bool, error) { return true, errors.New("db down") }, conflict, createErr, wrap); !errors.Is(got, createErr) {
		t.Errorf("recheck failed: got %v, want the create error kept", got)
	}
}
