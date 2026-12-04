package api

import "testing"

func TestComputePaginationEmptyTotal(t *testing.T) {
	pg := computePagination(0, 1, 20)
	if pg.TotalPages != 0 || pg.HasPrev || pg.HasNext {
		t.Fatalf("pagination for an empty list = %+v, want no pages and no navigation", pg)
	}
}
