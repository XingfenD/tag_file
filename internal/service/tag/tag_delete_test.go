package tag_test

import (
	"errors"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	svctag "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
)

func mustRow(t *testing.T, db *gorm.DB, v any) {
	t.Helper()
	if err := db.Create(v).Error; err != nil {
		t.Fatalf("create %+v: %v", v, err)
	}
}

// tag_group_tags and tag_values have no database-level foreign keys, so a bare
// DELETE FROM tags leaves rows that keep showing up as tags on the file and
// keep File.TagCnt above what the user can actually see.
func TestRemoveTagByID_CleansAssociationsAndCounter(t *testing.T) {
	db := testdb.New(t)
	appA := app.New(db)

	cat := model.TagCategory{CategoryName: "动物"}
	mustRow(t, db, &cat)
	doomed := model.Tag{CategoryID: cat.CategoryID, TagName: "英短"}
	keeper := model.Tag{CategoryID: cat.CategoryID, TagName: "布偶"}
	mustRow(t, db, &doomed)
	mustRow(t, db, &keeper)
	mustRow(t, db, &model.TagValue{TagID: doomed.TagID, Value: "蓝白"})

	f := model.File{FilePath: "a.jpg", FileName: "a.jpg", TagCnt: 2}
	mustRow(t, db, &f)
	group := model.TagGroup{FileID: f.FileID, GroupName: "default", IsDefault: true}
	mustRow(t, db, &group)
	mustRow(t, db, &model.TagGroupTag{GroupID: group.GroupID, FileID: f.FileID, TagID: doomed.TagID})
	mustRow(t, db, &model.TagGroupTag{GroupID: group.GroupID, FileID: f.FileID, TagID: keeper.TagID})

	svc := appA.Tag
	if err := svc.RemoveTagByID(doomed.TagID); err != nil {
		t.Fatalf("remove tag: %v", err)
	}

	var associations int64
	if err := db.Model(&model.TagGroupTag{}).Where("tag_id = ?", doomed.TagID).Count(&associations).Error; err != nil {
		t.Fatalf("count associations: %v", err)
	}
	if associations != 0 {
		t.Fatalf("orphan associations = %d, want 0", associations)
	}

	var values int64
	if err := db.Model(&model.TagValue{}).Where("tag_id = ?", doomed.TagID).Count(&values).Error; err != nil {
		t.Fatalf("count values: %v", err)
	}
	if values != 0 {
		t.Fatalf("orphan predefined values = %d, want 0", values)
	}

	var got model.File
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatalf("reload file: %v", err)
	}
	if got.TagCnt != 1 {
		t.Fatalf("TagCnt = %d, want 1", got.TagCnt)
	}

	var kept int64
	if err := db.Model(&model.TagGroupTag{}).Where("tag_id = ?", keeper.TagID).Count(&kept).Error; err != nil {
		t.Fatalf("count kept: %v", err)
	}
	if kept != 1 {
		t.Fatalf("sibling association lost: %d rows, want 1", kept)
	}
}

// Children of a deleted tag must stay reachable: ListTagTree walks down from
// the roots, so a dangling parent_id hides them from the tree while they are
// still applied to files.
func TestRemoveTagByID_ReparentsChildrenToRoot(t *testing.T) {
	db := testdb.New(t)
	appA := app.New(db)

	cat := model.TagCategory{CategoryName: "动物"}
	mustRow(t, db, &cat)
	parent := model.Tag{CategoryID: cat.CategoryID, TagName: "猫"}
	mustRow(t, db, &parent)
	child := model.Tag{CategoryID: cat.CategoryID, TagName: "英短", ParentID: &parent.TagID}
	mustRow(t, db, &child)

	svc := appA.Tag
	if err := svc.RemoveTagByID(parent.TagID); err != nil {
		t.Fatalf("remove parent: %v", err)
	}

	var got model.Tag
	if err := db.First(&got, child.TagID).Error; err != nil {
		t.Fatalf("reload child: %v", err)
	}
	if got.ParentID != nil {
		t.Fatalf("child parent_id = %d, want NULL", *got.ParentID)
	}

	tags, _, err := svc.ListTagsByCategoryID(0, 0, 0)
	if err != nil {
		t.Fatalf("list tags: %v", err)
	}
	if len(tags) != 1 || tags[0].TagID != child.TagID {
		t.Fatalf("remaining tags = %+v, want only the former child", tags)
	}
}

// Promoting a child to root must not create a duplicate root tag name: the
// delete is refused as a conflict and rolls back without side effects.
func TestRemoveTagByID_RootConflictRollsBack(t *testing.T) {
	db := testdb.New(t)
	appA := app.New(db)

	catAnimal := model.TagCategory{CategoryName: "动物"}
	catPet := model.TagCategory{CategoryName: "宠物"}
	mustRow(t, db, &catAnimal)
	mustRow(t, db, &catPet)

	existingRoot := model.Tag{CategoryID: catPet.CategoryID, TagName: "猫"}
	parent := model.Tag{CategoryID: catAnimal.CategoryID, TagName: "动物"}
	mustRow(t, db, &existingRoot)
	mustRow(t, db, &parent)
	child := model.Tag{CategoryID: catAnimal.CategoryID, TagName: "猫", ParentID: &parent.TagID}
	mustRow(t, db, &child)
	mustRow(t, db, &model.TagValue{TagID: parent.TagID, Value: "家养"})

	f := model.File{FilePath: "a.jpg", FileName: "a.jpg", TagCnt: 1}
	mustRow(t, db, &f)
	group := model.TagGroup{FileID: f.FileID, GroupName: "default", IsDefault: true}
	mustRow(t, db, &group)
	mustRow(t, db, &model.TagGroupTag{GroupID: group.GroupID, FileID: f.FileID, TagID: parent.TagID})

	err := appA.Tag.RemoveTagByID(parent.TagID)
	if !errors.Is(err, serr.Conflict) {
		t.Fatalf("RemoveTagByID(conflict) = %v, want serr.Conflict", err)
	}

	var gotParent, gotChild, gotRoot model.Tag
	if err := db.First(&gotParent, parent.TagID).Error; err != nil {
		t.Fatalf("parent vanished after conflict: %v", err)
	}
	if err := db.First(&gotChild, child.TagID).Error; err != nil {
		t.Fatalf("child vanished after conflict: %v", err)
	}
	if gotChild.ParentID == nil || *gotChild.ParentID != parent.TagID {
		t.Fatalf("child parent_id = %v, want %d after rollback", gotChild.ParentID, parent.TagID)
	}
	if err := db.First(&gotRoot, existingRoot.TagID).Error; err != nil {
		t.Fatalf("existing root vanished: %v", err)
	}

	var assoc, values int64
	if err := db.Model(&model.TagGroupTag{}).Where("tag_id = ?", parent.TagID).Count(&assoc).Error; err != nil {
		t.Fatalf("count associations: %v", err)
	}
	if assoc != 1 {
		t.Fatalf("associations after conflict = %d, want 1", assoc)
	}
	if err := db.Model(&model.TagValue{}).Where("tag_id = ?", parent.TagID).Count(&values).Error; err != nil {
		t.Fatalf("count values: %v", err)
	}
	if values != 1 {
		t.Fatalf("values after conflict = %d, want 1", values)
	}
	var gotFile model.File
	if err := db.First(&gotFile, f.FileID).Error; err != nil {
		t.Fatalf("reload file: %v", err)
	}
	if gotFile.TagCnt != 1 {
		t.Fatalf("TagCnt after conflict = %d, want 1", gotFile.TagCnt)
	}
}

// A child may carry the deleted parent's name; the deleted row does not count
// as a surviving root, so promotion still succeeds.
func TestRemoveTagByID_ChildNamedLikeDeletedRootBecomesRoot(t *testing.T) {
	db := testdb.New(t)
	appA := app.New(db)

	cat := model.TagCategory{CategoryName: "动物"}
	mustRow(t, db, &cat)
	parent := model.Tag{CategoryID: cat.CategoryID, TagName: "猫"}
	mustRow(t, db, &parent)
	child := model.Tag{CategoryID: cat.CategoryID, TagName: "猫", ParentID: &parent.TagID}
	mustRow(t, db, &child)

	if err := appA.Tag.RemoveTagByID(parent.TagID); err != nil {
		t.Fatalf("remove parent: %v", err)
	}
	var got model.Tag
	if err := db.First(&got, child.TagID).Error; err != nil {
		t.Fatalf("reload child: %v", err)
	}
	if got.ParentID != nil {
		t.Fatalf("child parent_id = %d, want NULL", *got.ParentID)
	}
}

// Existing duplicate roots that are not on a promoted child's name must not
// block unrelated deletes, including deleting one of those duplicate roots.
func TestRemoveTagByID_IgnoresUnrelatedDuplicateRoots(t *testing.T) {
	db := testdb.New(t)
	appA := app.New(db)

	cat := model.TagCategory{CategoryName: "动物"}
	mustRow(t, db, &cat)
	duplicates := make([]model.Tag, 3)
	for i := range duplicates {
		duplicates[i] = model.Tag{CategoryID: cat.CategoryID, TagName: "猫"}
		mustRow(t, db, &duplicates[i])
	}
	parent := model.Tag{CategoryID: cat.CategoryID, TagName: "动物"}
	mustRow(t, db, &parent)
	child := model.Tag{CategoryID: cat.CategoryID, TagName: "犬", ParentID: &parent.TagID}
	mustRow(t, db, &child)
	leaf := model.Tag{CategoryID: cat.CategoryID, TagName: "叶子"}
	mustRow(t, db, &leaf)

	svc := appA.Tag
	if err := svc.RemoveTagByID(leaf.TagID); err != nil {
		t.Fatalf("remove leaf alongside duplicate roots: %v", err)
	}
	if err := svc.RemoveTagByID(parent.TagID); err != nil {
		t.Fatalf("remove parent alongside duplicate roots: %v", err)
	}
	var gotChild model.Tag
	if err := db.First(&gotChild, child.TagID).Error; err != nil {
		t.Fatalf("reload promoted child: %v", err)
	}
	if gotChild.ParentID != nil {
		t.Fatalf("promoted child parent_id = %d, want NULL", *gotChild.ParentID)
	}
	if err := svc.RemoveTagByID(duplicates[0].TagID); err != nil {
		t.Fatalf("remove one of several duplicate roots: %v", err)
	}
}

// An ambiguous name is refused with the candidate list; deleting by each
// candidate ID must still cascade every association and counter the same way.
func TestRemoveTag_AmbiguousNameThenByID_Cascades(t *testing.T) {
	db := testdb.New(t)
	appA := app.New(db)

	catA := model.TagCategory{CategoryName: "动物"}
	catB := model.TagCategory{CategoryName: "颜色"}
	mustRow(t, db, &catA)
	mustRow(t, db, &catB)
	tagA := model.Tag{CategoryID: catA.CategoryID, TagName: "urgent"}
	tagB := model.Tag{CategoryID: catB.CategoryID, TagName: "urgent"}
	mustRow(t, db, &tagA)
	mustRow(t, db, &tagB)

	f := model.File{FilePath: "a.jpg", FileName: "a.jpg", TagCnt: 2}
	mustRow(t, db, &f)
	group := model.TagGroup{FileID: f.FileID, GroupName: "default", IsDefault: true}
	mustRow(t, db, &group)
	mustRow(t, db, &model.TagGroupTag{GroupID: group.GroupID, FileID: f.FileID, TagID: tagA.TagID})
	mustRow(t, db, &model.TagGroupTag{GroupID: group.GroupID, FileID: f.FileID, TagID: tagB.TagID})

	svc := appA.Tag
	_, err := svc.ResolveTagIDByName("urgent")
	var amb *svctag.AmbiguousTagError
	if !errors.As(err, &amb) {
		t.Fatalf("resolve ambiguous name = %v, want AmbiguousTagError", err)
	}
	if len(amb.Candidates) != 2 {
		t.Fatalf("candidates = %d, want 2", len(amb.Candidates))
	}
	removed := 0
	for _, c := range amb.Candidates {
		if err := svc.RemoveTagByID(c.ID); err != nil {
			t.Fatalf("remove by id %d: %v", c.ID, err)
		}
		removed++
	}
	if removed != 2 {
		t.Fatalf("deleted %d tags, want 2", removed)
	}

	var associations int64
	if err := db.Model(&model.TagGroupTag{}).Count(&associations).Error; err != nil {
		t.Fatalf("count associations: %v", err)
	}
	if associations != 0 {
		t.Fatalf("orphan associations = %d, want 0", associations)
	}

	var got model.File
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatalf("reload file: %v", err)
	}
	if got.TagCnt != 0 {
		t.Fatalf("TagCnt = %d, want 0", got.TagCnt)
	}
}
