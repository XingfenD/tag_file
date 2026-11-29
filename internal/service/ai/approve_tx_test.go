package ai_test

import (
	"errors"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/ai"
	"gorm.io/gorm"
)

// An approval is one unit: the tag, its association (with the counter it moves)
// and the review row commit together. A failed review write must not leave a
// real association behind a still-pending suggestion.
func TestApproveRollsBackAssociationWhenReviewWriteFails(t *testing.T) {
	setupTestDB(t)
	captureLogs(t)

	f := seedFile(t, "clothes/shirt.jpg")
	if _, err := newCategorySvc().AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	id := seedSuggestion(t, f.FileID, "服饰", "衬衫", "白色")

	if err := testDB.Callback().Update().Before("gorm:update").Register("test:fail_suggestions", func(tx *gorm.DB) {
		if tx.Statement.Table == "ai_suggestions" {
			tx.AddError(errors.New("injected suggestion update failure"))
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}

	n, failures, err := newAISvc().Approve([]uint{id})
	if err != nil {
		t.Fatalf("Approve returned a batch error: %v", err)
	}
	if n != 0 || len(failures) != 1 || failures[0].ID != id {
		t.Fatalf("Approve = (%d, %v), want the one id reported as a failure", n, failures)
	}

	if got := suggestionOf(t, id); got.ReviewStatus != ai.ReviewPending {
		t.Errorf("review_status = %q, want %q after rollback", got.ReviewStatus, ai.ReviewPending)
	}
	var assoc int64
	if err := testDB.Model(&model.TagGroupTag{}).Where("file_id = ?", f.FileID).Count(&assoc).Error; err != nil {
		t.Fatalf("count associations: %v", err)
	}
	if assoc != 0 {
		t.Errorf("association rows = %d after rollback, want 0", assoc)
	}
	var tags int64
	if err := testDB.Model(&model.Tag{}).Where("tag_name = ?", "衬衫").Count(&tags).Error; err != nil {
		t.Fatalf("count tags: %v", err)
	}
	if tags != 0 {
		t.Errorf("tag created for a rolled-back approval: %d rows", tags)
	}

	got, err := newFileSvc().FindByID(f.FileID)
	if err != nil || got == nil {
		t.Fatalf("find file: %v", err)
	}
	if got.TagCnt != 0 {
		t.Errorf("TagCnt = %d after rollback, want 0", got.TagCnt)
	}
}
