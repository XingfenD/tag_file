package api

import (
	"errors"
	"testing"
)

func TestLoadPagedFirstPageNeedsNoReload(t *testing.T) {
	var offsets []int
	rows, pg, err := loadPaged(1, 10, func(offset, limit int) ([]string, int64, error) {
		offsets = append(offsets, offset)
		return []string{"a"}, 25, nil
	})
	if err != nil {
		t.Fatalf("loadPaged: %v", err)
	}
	if len(offsets) != 1 || offsets[0] != 0 {
		t.Errorf("offsets = %v, want one call at 0", offsets)
	}
	if pg.Page != 1 || pg.Total != 25 || pg.TotalPages != 3 || !pg.HasNext {
		t.Errorf("pagination = %+v, want page 1 of 3 with next", pg)
	}
	if len(rows) != 1 || rows[0] != "a" {
		t.Errorf("rows = %v, want [a]", rows)
	}
}

func TestLoadPagedClampsAndReloads(t *testing.T) {
	var offsets []int
	rows, pg, err := loadPaged(5, 10, func(offset, limit int) ([]string, int64, error) {
		offsets = append(offsets, offset)
		if offset == 10 {
			return []string{"k"}, 12, nil
		}
		return nil, 12, nil
	})
	if err != nil {
		t.Fatalf("loadPaged: %v", err)
	}
	if len(offsets) != 2 || offsets[1] != 10 {
		t.Errorf("offsets = %v, want a reload at the clamped offset 10", offsets)
	}
	if pg.Page != 2 || pg.TotalPages != 2 || pg.HasNext {
		t.Errorf("pagination = %+v, want clamped page 2 of 2", pg)
	}
	if len(rows) != 1 || rows[0] != "k" {
		t.Errorf("rows = %v, want the clamped page rows [k]", rows)
	}
}

func TestLoadPagedPropagatesErrors(t *testing.T) {
	sentinel := errors.New("boom")
	if _, _, err := loadPaged(1, 10, func(offset, limit int) ([]string, int64, error) {
		return nil, 0, sentinel
	}); !errors.Is(err, sentinel) {
		t.Errorf("first load error: got %v, want the sentinel", err)
	}
	if _, _, err := loadPaged(5, 10, func(offset, limit int) ([]string, int64, error) {
		if offset == 0 {
			return nil, 25, nil
		}
		return nil, 0, sentinel
	}); !errors.Is(err, sentinel) {
		t.Errorf("reload error: got %v, want the sentinel", err)
	}
}
