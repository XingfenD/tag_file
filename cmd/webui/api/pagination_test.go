package api

import "testing"

func TestComputePaginationEmptyTotal(t *testing.T) {
	pg := computePagination(0, 1, 20)
	if pg.Start != 0 || pg.End != 0 {
		t.Fatalf("pagination for an empty list = start %d end %d, want 0/0", pg.Start, pg.End)
	}
}
