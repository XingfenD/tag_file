package serr

import (
	"errors"
	"fmt"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		err  error
		kind error
		msg  string
		ok   bool
	}{
		{"not found", fmt.Errorf("outer: %w", NotFoundf("缺少 %d", 7)), NotFound, "outer: 缺少 7", true},
		{"conflict", Conflictf("重名 %s", "猫"), Conflict, "重名 猫", true},
		{"invalid", Invalidf("非法 %s", "x"), Invalid, "非法 x", true},
		{"internal", errors.New("database is locked"), nil, "", false},
	}
	for _, tc := range cases {
		kind, msg, ok := Classify(tc.err)
		if kind != tc.kind || msg != tc.msg || ok != tc.ok {
			t.Errorf("%s: Classify = (%v, %q, %v), want (%v, %q, %v)",
				tc.name, kind, msg, ok, tc.kind, tc.msg, tc.ok)
		}
	}
}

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
