package ai

import "testing"

// The served enumerations are contract surfaces for the WebUI: they must
// equal the constants, and a file-level status must never be derived from a
// review state a human has not reached (rejected has no file status).
func TestStatusEnumerationsMatchConstants(t *testing.T) {
	wantTask := []string{TaskQueued, TaskRunning, TaskDone, TaskFailed}
	if got := TaskStatuses(); !equalStrings(got, wantTask) {
		t.Errorf("TaskStatuses() = %v, want %v", got, wantTask)
	}

	wantAI := []string{AIStatusRunning, AIStatusFailed, AIStatusPending, AIStatusApproved}
	if got := AIStatuses(); !equalStrings(got, wantAI) {
		t.Errorf("AIStatuses() = %v, want %v", got, wantAI)
	}

	for _, s := range AIStatuses() {
		if s == ReviewRejected {
			t.Errorf("AIStatuses() 含 %q：被拒建议不派生文件级状态", s)
		}
	}

	wantRefine := []string{RefinePending, RefineDone, RefineFailed}
	if got := RefineStatuses(); !equalStrings(got, wantRefine) {
		t.Errorf("RefineStatuses() = %v, want %v", got, wantRefine)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
