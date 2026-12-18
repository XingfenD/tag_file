package ai_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	"github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

// task_id stays 0: the review gate reads only suggestions and files.
func seedSuggestion(t *testing.T, fileID uint, category, tag, value string) uint {
	t.Helper()
	items := []model.AISuggestion{{
		FileID:            fileID,
		CategoryName:      category,
		TagName:           tag,
		TagValue:          value,
		FinalCategoryName: category,
		FinalTagName:      tag,
		FinalValue:        value,
		ReviewStatus:      ai.ReviewPending,
	}}
	if err := repoAI.NewRepository(dbOf(t)).CreateSuggestions(items); err != nil {
		t.Fatalf("seed suggestion: %v", err)
	}
	return items[0].SuggestionID
}

func suggestionOf(t *testing.T, id uint) *model.AISuggestion {
	t.Helper()
	got, err := repoAI.NewRepository(dbOf(t)).FindSuggestion(id)
	if err != nil {
		t.Fatalf("find suggestion %d: %v", id, err)
	}
	if got == nil {
		t.Fatalf("suggestion %d vanished", id)
	}
	return got
}

// Bypasses Service.UpdateSuggestion so approval tests do not depend on the edit path.
func setFinal(t *testing.T, id uint, category, tag, value string) {
	t.Helper()
	suggestion := suggestionOf(t, id)
	if _, err := repoAI.NewRepository(dbOf(t)).UpdateSuggestion(suggestion).SetFinal(category, tag, value, nil).Exec(); err != nil {
		t.Fatalf("set final: %v", err)
	}
}

func fileTagState(t *testing.T, filePath string, fileID uint) []model.TagGroupTag {
	t.Helper()
	fs := newFileSvc(t)
	assoc, _, err := fs.ListFileTags(filePath, 0, 0)
	if err != nil {
		t.Fatalf("list tags of %s: %v", filePath, err)
	}
	got, err := fs.FindByID(fileID)
	if err != nil {
		t.Fatalf("find file %d: %v", fileID, err)
	}
	if got == nil {
		t.Fatalf("file %d vanished", fileID)
	}
	if got.TagCnt != len(assoc) {
		t.Fatalf("file %s: TagCnt = %d but associations = %d", filePath, got.TagCnt, len(assoc))
	}
	return assoc
}

func libraryNames(t *testing.T, categoryName string) []string {
	t.Helper()
	tags, _, err := listTagsOf(t, categoryName)
	if err != nil {
		t.Fatalf("list tags of %s: %v", categoryName, err)
	}
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.TagName)
	}
	return names
}

func TestApprove_CreatesTagAndAssociatesValue(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/pants.jpg")
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	id := seedSuggestion(t, f.FileID, "服饰", "裤子", "黑色")

	n, failures, err := newAISvc(t).Approve([]uint{id})
	if err != nil || n != 1 || len(failures) != 0 {
		t.Fatalf("Approve = (%d, %v, %v), want (1, [], nil)", n, failures, err)
	}
	tags, _, err := listTagsOf(t, "服饰")
	if err != nil || len(tags) != 1 || tags[0].TagName != "裤子" {
		t.Fatalf("expected new tag 裤子, got %v (%v)", tags, err)
	}
	pantsID, err := newTagSvc(t).ResolveTagIDByName("裤子")
	if err != nil {
		t.Fatalf("resolve 裤子: %v", err)
	}
	vals, err := newTagSvc(t).ListTagValuesByID(pantsID)
	if err != nil || len(vals) != 0 {
		t.Fatalf("approved value must not enter predefined dictionary, got %v", vals)
	}
	fs := newFileSvc(t)
	assoc, _, err := fs.ListFileTags(f.FilePath, 0, 0)
	if err != nil || len(assoc) != 1 || assoc[0].TagValue != "黑色" {
		t.Fatalf("expected association value 黑色, got %v (%v)", assoc, err)
	}
	got, _ := fs.FindByID(f.FileID)
	if got.TagCnt != 1 {
		t.Fatalf("TagCnt = %d, want 1", got.TagCnt)
	}

	reviewed := suggestionOf(t, id)
	if reviewed.ReviewStatus != ai.ReviewApproved {
		t.Fatalf("review_status = %q, want %q", reviewed.ReviewStatus, ai.ReviewApproved)
	}
	if reviewed.ApprovedTagID == nil || *reviewed.ApprovedTagID != tags[0].TagID {
		t.Fatalf("approved_tag_id = %v, want %d", reviewed.ApprovedTagID, tags[0].TagID)
	}
	if reviewed.ReviewedAt == nil {
		t.Fatal("expected reviewed_at written on approve")
	}
	if reviewed.CategoryName != "服饰" || reviewed.TagName != "裤子" || reviewed.TagValue != "黑色" {
		t.Fatalf("raw output must stay as the model wrote it, got %q/%q/%q",
			reviewed.CategoryName, reviewed.TagName, reviewed.TagValue)
	}
}

func TestApprove_ReusesExistingTagAndDedupesAcrossFiles(t *testing.T) {
	setupTestDB(t)
	left := seedFile(t, "clothes/socks_left.jpg")
	right := seedFile(t, "clothes/socks_right.jpg")
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	leftID := seedSuggestion(t, left.FileID, "服饰", "袜子", "黑色")
	rightID := seedSuggestion(t, right.FileID, "服饰", "袜子", "黑色")

	for _, id := range []uint{leftID, rightID} {
		n, failures, err := newAISvc(t).Approve([]uint{id})
		if err != nil || n != 1 || len(failures) != 0 {
			t.Fatalf("Approve(%d) = (%d, %v, %v), want (1, [], nil)", id, n, failures, err)
		}
	}

	tags, _, err := listTagsOf(t, "服饰")
	if err != nil || len(tags) != 1 || tags[0].TagName != "袜子" {
		t.Fatalf("expected exactly one tag 袜子, got %v (%v)", tags, err)
	}
	for _, suggestionID := range []uint{leftID, rightID} {
		reviewed := suggestionOf(t, suggestionID)
		if reviewed.ApprovedTagID == nil || *reviewed.ApprovedTagID != tags[0].TagID {
			t.Fatalf("suggestion %d: approved_tag_id = %v, want the one shared tag %d",
				suggestionID, reviewed.ApprovedTagID, tags[0].TagID)
		}
	}

	for _, f := range []*model.File{left, right} {
		assoc := fileTagState(t, f.FilePath, f.FileID)
		if len(assoc) != 1 || assoc[0].TagID != tags[0].TagID || assoc[0].TagValue != "黑色" {
			t.Fatalf("file %s: expected one association to tag %d with value 黑色, got %v", f.FilePath, tags[0].TagID, assoc)
		}
	}
}

func TestApprove_DuplicatePendingRowsShareOneAssociation(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/pants.jpg")
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	first := seedSuggestion(t, f.FileID, "服饰", "裤子", "黑色")
	second := seedSuggestion(t, f.FileID, "服饰", "裤子", "黑色")

	n, failures, err := newAISvc(t).Approve([]uint{first, second})
	if err != nil || n != 2 || len(failures) != 0 {
		t.Fatalf("Approve = (%d, %v, %v), want (2, [], nil)", n, failures, err)
	}

	assoc := fileTagState(t, f.FilePath, f.FileID)
	if len(assoc) != 1 || assoc[0].TagValue != "黑色" {
		t.Fatalf("file %s: expected one association with value 黑色, got %v", f.FilePath, assoc)
	}

	groups, err := newFileSvc(t).ListGroups(f.FilePath)
	if err != nil {
		t.Fatalf("list groups of %s: %v", f.FilePath, err)
	}
	var defaultGroupID uint
	for _, group := range groups {
		if group.IsDefault {
			defaultGroupID = group.GroupID
		}
	}
	if defaultGroupID == 0 {
		t.Fatalf("approval must have left a default group on %s, got %v", f.FilePath, groups)
	}
	if assoc[0].GroupID != defaultGroupID {
		t.Fatalf("association sits in group %d, want the default group %d", assoc[0].GroupID, defaultGroupID)
	}

	tags, _, err := listTagsOf(t, "服饰")
	if err != nil || len(tags) != 1 || tags[0].TagName != "裤子" {
		t.Fatalf("expected exactly one tag 裤子, got %v (%v)", tags, err)
	}
	if assoc[0].TagID != tags[0].TagID {
		t.Fatalf("association points at tag %d, want the one library tag %d", assoc[0].TagID, tags[0].TagID)
	}
	for _, suggestionID := range []uint{first, second} {
		reviewed := suggestionOf(t, suggestionID)
		if reviewed.ReviewStatus != ai.ReviewApproved {
			t.Fatalf("suggestion %d: review_status = %q, want approved — the dedupe-skip path must still write the review record",
				suggestionID, reviewed.ReviewStatus)
		}
		if reviewed.ApprovedTagID == nil || *reviewed.ApprovedTagID != tags[0].TagID {
			t.Fatalf("suggestion %d: approved_tag_id = %v, want the one shared tag %d",
				suggestionID, reviewed.ApprovedTagID, tags[0].TagID)
		}
	}
}

func TestApprove_TwiceIsNoOpAndKeepsTagCnt(t *testing.T) {
	setupTestDB(t)
	first := seedFile(t, "clothes/pants.jpg")
	second := seedFile(t, "clothes/shirt.jpg")
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	id := seedSuggestion(t, first.FileID, "服饰", "裤子", "黑色")
	freshID := seedSuggestion(t, second.FileID, "服饰", "衬衫", "白色")

	if n, failures, err := newAISvc(t).Approve([]uint{id}); err != nil || n != 1 || len(failures) != 0 {
		t.Fatalf("first Approve = (%d, %v, %v), want (1, [], nil)", n, failures, err)
	}

	n, failures, err := newAISvc(t).Approve([]uint{id})
	if err != nil {
		t.Fatalf("second Approve returned error: %v", err)
	}
	if n != 0 {
		t.Fatalf("second Approve counted %d successes, want 0", n)
	}
	if len(failures) != 1 || failures[0].ID != id || failures[0].Code != ai.FailReviewed {
		t.Fatalf("second Approve failures = %v, want one reviewed failure for id %d", failures, id)
	}

	missingID := uint(100000)
	n, failures, err = newAISvc(t).Approve([]uint{id, missingID, freshID})
	if err != nil {
		t.Fatalf("mixed Approve returned error: %v", err)
	}
	if n != 1 {
		t.Fatalf("mixed Approve counted %d successes, want 1 (one bad id must not drag the batch down)", n)
	}
	if len(failures) != 2 {
		t.Fatalf("mixed Approve failures = %v, want the 已审核 one and the missing-row one", failures)
	}
	if failures[0].ID != id || failures[0].Code != ai.FailReviewed {
		t.Fatalf("mixed Approve failures[0] = %v, want reviewed for id %d", failures[0], id)
	}
	if failures[1].ID != missingID || failures[1].Code != ai.FailMissing {
		t.Fatalf("mixed Approve failures[1] = %v, want a missing-row failure for id %d", failures[1], missingID)
	}

	assoc := fileTagState(t, first.FilePath, first.FileID)
	if len(assoc) != 1 || assoc[0].TagValue != "黑色" {
		t.Fatalf("file %s: associations = %v, want the single 黑色 one", first.FilePath, assoc)
	}
	if names := libraryNames(t, "服饰"); len(names) != 2 {
		t.Fatalf("服饰 must hold exactly 裤子 and 衬衫, got %v", names)
	}
}

func TestApprove_MissingCategoryFailsWithoutSideEffects(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/pants.jpg")
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	id := seedSuggestion(t, f.FileID, "服饰", "裤子", "黑色")
	setFinal(t, id, "服饰备用", "裤子", "黑色")

	n, failures, err := newAISvc(t).Approve([]uint{id})
	if err != nil {
		t.Fatalf("Approve returned error for one unknown category: %v", err)
	}
	if n != 0 || len(failures) != 1 || failures[0].ID != id {
		t.Fatalf("Approve = (%d, %v, nil), want (0, [one failure for %d], nil)", n, failures, id)
	}
	if failures[0].Code != ai.FailFailed {
		t.Fatalf("failure = %v, want the missing category reported as failed", failures[0])
	}

	reviewed := suggestionOf(t, id)
	if reviewed.ReviewStatus != ai.ReviewPending || reviewed.ApprovedTagID != nil || reviewed.ReviewedAt != nil {
		t.Fatalf("failed approval must leave the suggestion pending, got %+v", reviewed)
	}
	categories, _, err := newCategorySvc(t).ListCategories(0, 0)
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}
	for _, category := range categories {
		if category.CategoryName == "服饰备用" {
			t.Fatal("a missing category must not be created by approval")
		}
	}
	if names := libraryNames(t, "服饰"); len(names) != 0 {
		t.Fatalf("no tag may be created for a failed approval, got %v", names)
	}
	if assoc := fileTagState(t, f.FilePath, f.FileID); len(assoc) != 0 {
		t.Fatalf("file must stay untagged, got %v", assoc)
	}
}

func TestApprove_SameTagNameInOtherCategoryNeverBorrowsTag(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/cat.jpg")
	animals, err := newCategorySvc(t).AddCategory("动物", "")
	if err != nil {
		t.Fatalf("seed category 动物: %v", err)
	}
	if _, err := newCategorySvc(t).AddCategory("植物", ""); err != nil {
		t.Fatalf("seed category 植物: %v", err)
	}
	existing, err := newTagSvc(t).AddTag(animals.CategoryID, "猫", "", 0)
	if err != nil {
		t.Fatalf("seed tag: %v", err)
	}
	id := seedSuggestion(t, f.FileID, "动物", "猫", "橘色")
	setFinal(t, id, "植物", "猫", "橘色")

	n, failures, err := newAISvc(t).Approve([]uint{id})
	if err != nil {
		t.Fatalf("Approve returned error: %v", err)
	}
	if n != 0 || len(failures) != 1 || failures[0].ID != id {
		t.Fatalf("Approve = (%d, %v, nil), want (0, [one failure for %d], nil)", n, failures, id)
	}
	if failures[0].Code != ai.FailFailed {
		t.Fatalf("failure = %v, want the duplicate-name refusal reported as failed", failures[0])
	}

	if names := libraryNames(t, "植物"); len(names) != 0 {
		t.Fatalf("植物 must hold no new tag, got %v", names)
	}
	tagsAnimal, _, err := listTagsOf(t, "动物")
	if err != nil || len(tagsAnimal) != 1 || tagsAnimal[0].TagID != existing.TagID || tagsAnimal[0].TagName != "猫" {
		t.Fatalf("动物's 猫 must be untouched, got %v (%v)", tagsAnimal, err)
	}
	reviewed := suggestionOf(t, id)
	if reviewed.ReviewStatus != ai.ReviewPending || reviewed.ApprovedTagID != nil {
		t.Fatalf("the refused suggestion must stay pending and unlinked, got %+v", reviewed)
	}
	if assoc := fileTagState(t, f.FilePath, f.FileID); len(assoc) != 0 {
		t.Fatalf("file must stay untagged, got %v", assoc)
	}
}

func TestUpdateSuggestion_OnlyFinalFieldsAndPendingOnly(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/pants.jpg")
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category 服饰: %v", err)
	}
	if _, err := newCategorySvc(t).AddCategory("配饰", ""); err != nil {
		t.Fatalf("seed category 配饰: %v", err)
	}
	id := seedSuggestion(t, f.FileID, "服饰", "裤子", "黑色")

	if err := newAISvc(t).UpdateSuggestion(id, "配饰", "手链", "银色", nil); err != nil {
		t.Fatalf("UpdateSuggestion: %v", err)
	}
	edited := suggestionOf(t, id)
	if edited.CategoryName != "服饰" || edited.TagName != "裤子" || edited.TagValue != "黑色" {
		t.Fatalf("raw output must stay untouched, got %q/%q/%q",
			edited.CategoryName, edited.TagName, edited.TagValue)
	}
	if edited.FinalCategoryName != "配饰" || edited.FinalTagName != "手链" || edited.FinalValue != "银色" {
		t.Fatalf("Final* = %q/%q/%q, want 配饰/手链/银色",
			edited.FinalCategoryName, edited.FinalTagName, edited.FinalValue)
	}
	if edited.ReviewStatus != ai.ReviewPending {
		t.Fatalf("editing must not review anything, review_status = %q", edited.ReviewStatus)
	}

	if n, failures, err := newAISvc(t).Approve([]uint{id}); err != nil || n != 1 || len(failures) != 0 {
		t.Fatalf("Approve = (%d, %v, %v), want (1, [], nil)", n, failures, err)
	}
	if names := libraryNames(t, "配饰"); len(names) != 1 || names[0] != "手链" {
		t.Fatalf("配饰 must hold exactly the edited 手链, got %v", names)
	}
	if names := libraryNames(t, "服饰"); len(names) != 0 {
		t.Fatalf("the original category must gain nothing, got %v", names)
	}

	if err := newAISvc(t).UpdateSuggestion(id, "服饰", "裤子", "黑色", nil); err == nil {
		t.Fatal("expected updating an approved suggestion to fail")
	}
	frozen := suggestionOf(t, id)
	if frozen.FinalTagName != "手链" || frozen.ReviewStatus != ai.ReviewApproved {
		t.Fatalf("the refused edit must not have landed, got %+v", frozen)
	}
}

func TestReject_MarksRejectedWithoutTagging(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/pants.jpg")
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	id := seedSuggestion(t, f.FileID, "服饰", "裤子", "黑色")

	n, failures, err := newAISvc(t).Reject([]uint{id})
	if err != nil || n != 1 || len(failures) != 0 {
		t.Fatalf("Reject = (%d, %v, %v), want (1, [], nil)", n, failures, err)
	}

	reviewed := suggestionOf(t, id)
	if reviewed.ReviewStatus != ai.ReviewRejected {
		t.Fatalf("review_status = %q, want %q", reviewed.ReviewStatus, ai.ReviewRejected)
	}
	if reviewed.ApprovedTagID != nil {
		t.Fatalf("a rejection must not point at a tag, got %v", *reviewed.ApprovedTagID)
	}
	if reviewed.ReviewedAt == nil {
		t.Fatal("expected reviewed_at written on reject")
	}
	all, total, err := listTagsOf(t, "")
	if err != nil || total != 0 || len(all) != 0 {
		t.Fatalf("rejecting must create no tag, got %v (%v)", all, err)
	}
	if assoc := fileTagState(t, f.FilePath, f.FileID); len(assoc) != 0 {
		t.Fatalf("file must stay untagged, got %v", assoc)
	}
	if n, failures, err := newAISvc(t).Approve([]uint{id}); err != nil || n != 0 || len(failures) != 1 ||
		failures[0].Code != ai.FailReviewed {
		t.Fatalf("Approve after Reject = (%d, %v, %v), want (0, [one reviewed failure], nil)", n, failures, err)
	}
	if suggestionOf(t, id).ReviewStatus != ai.ReviewRejected {
		t.Fatal("a rejected suggestion must not be flip-able to approved")
	}
}

// Creates nested 沙滩 under 户外 and 室内; returns the indoor one.
func seedTwoBeaches(t *testing.T) *model.Tag {
	t.Helper()
	category, err := newCategorySvc(t).AddCategory("场景", "")
	if err != nil {
		t.Fatalf("seed category: %v", err)
	}
	outdoor, err := newTagSvc(t).AddTag(category.CategoryID, "户外", "", 0)
	if err != nil {
		t.Fatalf("seed 户外: %v", err)
	}
	indoor, err := newTagSvc(t).AddTag(category.CategoryID, "室内", "", 0)
	if err != nil {
		t.Fatalf("seed 室内: %v", err)
	}
	if _, err := newTagSvc(t).AddTag(category.CategoryID, "沙滩", "", outdoor.TagID); err != nil {
		t.Fatalf("seed 户外/沙滩: %v", err)
	}
	beach, err := newTagSvc(t).AddTag(category.CategoryID, "沙滩", "", indoor.TagID)
	if err != nil {
		t.Fatalf("seed 室内/沙滩: %v", err)
	}
	return beach
}

func TestApprove_PinnedTagIDFilesAgainstThatTag(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/beach.jpg")
	indoorBeach := seedTwoBeaches(t)

	id := seedSuggestion(t, f.FileID, "场景", "沙滩", "金色")
	if err := newAISvc(t).UpdateSuggestion(id, "场景", "沙滩", "金色", &indoorBeach.TagID); err != nil {
		t.Fatalf("pin tag: %v", err)
	}
	if got := suggestionOf(t, id); got.FinalTagID == nil || *got.FinalTagID != indoorBeach.TagID {
		t.Fatalf("final_tag_id = %v, want the pinned %d to persist", got.FinalTagID, indoorBeach.TagID)
	}

	n, failures, err := newAISvc(t).Approve([]uint{id})
	if err != nil || n != 1 || len(failures) != 0 {
		t.Fatalf("Approve = (%d, %v, %v), want (1, [], nil)", n, failures, err)
	}
	if reviewed := suggestionOf(t, id); reviewed.ApprovedTagID == nil || *reviewed.ApprovedTagID != indoorBeach.TagID {
		t.Fatalf("approved_tag_id = %v, want the pinned tag %d", reviewed.ApprovedTagID, indoorBeach.TagID)
	}
	if assoc := fileTagState(t, f.FilePath, f.FileID); len(assoc) != 1 || assoc[0].TagID != indoorBeach.TagID {
		t.Fatalf("associations = %+v, want only the pinned tag", assoc)
	}
}

func TestApprove_AmbiguousNameWithoutPinIsRefused(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/beach.jpg")
	seedTwoBeaches(t)

	id := seedSuggestion(t, f.FileID, "场景", "沙滩", "金色")
	n, failures, err := newAISvc(t).Approve([]uint{id})
	if err != nil {
		t.Fatalf("Approve returned error: %v", err)
	}
	if n != 0 || len(failures) != 1 || failures[0].ID != id {
		t.Fatalf("Approve = (%d, %v, nil), want (0, [one failure for %d], nil)", n, failures, id)
	}
	if failures[0].Code != ai.FailFailed {
		t.Fatalf("failure = %v, want the ambiguity reported as failed", failures[0])
	}
	if reviewed := suggestionOf(t, id); reviewed.ReviewStatus != ai.ReviewPending || reviewed.ApprovedTagID != nil {
		t.Fatalf("the refused suggestion must stay pending and unlinked, got %+v", reviewed)
	}
	if assoc := fileTagState(t, f.FilePath, f.FileID); len(assoc) != 0 {
		t.Fatalf("file must stay untagged, got %v", assoc)
	}
}

func TestApprove_PinnedTagFromAnotherCategoryIsRefused(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/beach.jpg")
	seedTwoBeaches(t)
	other, err := newCategorySvc(t).AddCategory("其它", "")
	if err != nil {
		t.Fatalf("seed category 其它: %v", err)
	}
	foreign, err := newTagSvc(t).AddTag(other.CategoryID, "石头", "", 0)
	if err != nil {
		t.Fatalf("seed foreign tag: %v", err)
	}

	id := seedSuggestion(t, f.FileID, "场景", "沙滩", "金色")
	if err := newAISvc(t).UpdateSuggestion(id, "场景", "沙滩", "金色", &foreign.TagID); err != nil {
		t.Fatalf("pin foreign tag: %v", err)
	}
	n, failures, err := newAISvc(t).Approve([]uint{id})
	if err != nil {
		t.Fatalf("Approve returned error: %v", err)
	}
	if n != 0 || len(failures) != 1 || failures[0].ID != id {
		t.Fatalf("Approve = (%d, %v, nil), want (0, [one failure for %d], nil)", n, failures, id)
	}
	if reviewed := suggestionOf(t, id); reviewed.ReviewStatus != ai.ReviewPending || reviewed.ApprovedTagID != nil {
		t.Fatalf("the refused suggestion must stay pending and unlinked, got %+v", reviewed)
	}
	if assoc := fileTagState(t, f.FilePath, f.FileID); len(assoc) != 0 {
		t.Fatalf("file must stay untagged, got %v", assoc)
	}
}

func TestUpdateSuggestion_RewritingFinalValuesClearsThePin(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/beach.jpg")
	indoorBeach := seedTwoBeaches(t)

	id := seedSuggestion(t, f.FileID, "场景", "沙滩", "金色")
	if err := newAISvc(t).UpdateSuggestion(id, "场景", "沙滩", "金色", &indoorBeach.TagID); err != nil {
		t.Fatalf("pin tag: %v", err)
	}
	if err := newAISvc(t).UpdateSuggestion(id, "场景", "礁石", "金色", nil); err != nil {
		t.Fatalf("rename without pin: %v", err)
	}
	if got := suggestionOf(t, id); got.FinalTagID != nil {
		t.Fatalf("final_tag_id = %d, want nil after a rename", *got.FinalTagID)
	}
}

func TestApprove_EmptyEditableFieldsKeepPublicMessage(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/pants.jpg")
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	pin := uint(12345)
	cases := []struct {
		name     string
		category string
		tag      string
		pin      *uint
	}{
		{"empty category", "", "裤子", nil},
		{"empty tag name", "服饰", "", nil},
		{"pinned empty category", "", "裤子", &pin},
	}
	logs := captureLogs(t)
	for _, tc := range cases {
		id := seedSuggestion(t, f.FileID, "服饰", "裤子", "黑色")
		if err := newAISvc(t).UpdateSuggestion(id, tc.category, tc.tag, "黑色", tc.pin); err != nil {
			t.Fatalf("%s: edit suggestion: %v", tc.name, err)
		}
		n, failures, err := newAISvc(t).Approve([]uint{id})
		if err != nil {
			t.Fatalf("%s: Approve returned batch error: %v", tc.name, err)
		}
		if n != 0 || len(failures) != 1 || failures[0].Code != ai.FailFailed {
			t.Fatalf("%s: Approve = (%d, %v, nil), want one failed row", tc.name, n, failures)
		}
		if failures[0].Msg == "" || failures[0].Msg == serr.InternalMessage {
			t.Errorf("%s: failure msg = %q, want non-empty public message", tc.name, failures[0].Msg)
		}
		if got := logs.count(); got != 0 {
			t.Errorf("%s: public validation logged %d internal error line(s)", tc.name, got)
		}
	}
}

func TestUpdateSuggestion_RejectsOverlongEditableFields(t *testing.T) {
	setupTestDB(t)
	f := seedFile(t, "clothes/pants.jpg")
	id := seedSuggestion(t, f.FileID, "类型", "标签", "值")
	longName := strings.Repeat("名", constant.NameMaxRunes+1)
	longValue := strings.Repeat("值", constant.ValueMaxRunes+1)
	cases := []struct {
		name, category, tag, value string
	}{
		{"category", longName, "标签", "值"},
		{"tag", "类型", longName, "值"},
		{"value", "类型", "标签", longValue},
	}
	for _, tc := range cases {
		err := newAISvc(t).UpdateSuggestion(id, tc.category, tc.tag, tc.value, nil)
		if !errors.Is(err, serr.Invalid) {
			t.Errorf("%s: UpdateSuggestion = %v, want serr.Invalid", tc.name, err)
		}
	}
	got := suggestionOf(t, id)
	if got.FinalCategoryName != "类型" || got.FinalTagName != "标签" || got.FinalValue != "值" {
		t.Fatalf("rejected edits changed suggestion to %q/%q/%q", got.FinalCategoryName, got.FinalTagName, got.FinalValue)
	}
}
