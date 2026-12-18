package search_test

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/model"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/service/search"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
	"testing"
)

func newSearchService(db *gorm.DB) *search.Service {
	return app.New(db).Search
}

func setupSearchDB(t *testing.T) *search.Service {
	t.Helper()
	db := testdb.New(t)
	must(t, db, &model.TagCategory{CategoryName: "类型"})
	var cat model.TagCategory
	if err := db.Where("category_name = ?", "类型").First(&cat).Error; err != nil {
		t.Fatalf("load category: %v", err)
	}
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "tmp"}
	must(t, db, &tag)

	tagged := model.File{FilePath: "a.jpg", FileName: "a.jpg", FileSize: 10, FileType: "image/jpeg"}
	plain := model.File{FilePath: "b.jpg", FileName: "b.jpg", FileSize: 20, FileType: "image/jpeg"}
	must(t, db, &tagged)
	must(t, db, &plain)

	group := model.TagGroup{FileID: tagged.FileID, GroupName: "default", IsDefault: true}
	must(t, db, &group)
	must(t, db, &model.TagGroupTag{GroupID: group.GroupID, FileID: tagged.FileID, TagID: tag.TagID})

	return newSearchService(db)
}

func must(t *testing.T, db *gorm.DB, v any) {
	t.Helper()
	if err := db.Create(v).Error; err != nil {
		t.Fatalf("create %+v: %v", v, err)
	}
}

func resultPaths(t *testing.T, files []search.FileWithTags) []string {
	t.Helper()
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.File.FilePath)
	}
	return paths
}

// An unresolvable tag has to constrain the result, not vanish from the WHERE
// clause: a dropped "has" condition silently turns into "every file matches".
func TestSearchByQuery_UnknownTagHas_ReturnsNoFiles(t *testing.T) {
	svc := setupSearchDB(t)

	got, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "tag", Op: "has", Value: "ghost"},
		},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("results = %v, want none", resultPaths(t, got))
	}

	_, total, err := svc.SearchByQueryPaged(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "tag", Op: "has", Value: "ghost"},
		},
	}, 0, 20)
	if err != nil {
		t.Fatalf("paged search: %v", err)
	}
	if total != 0 {
		t.Fatalf("paged total = %d, want 0", total)
	}
}

func TestSearchByQuery_UnknownTagNotHas_ReturnsAllFiles(t *testing.T) {
	svc := setupSearchDB(t)

	got, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "tag", Op: "not_has", Value: "ghost"},
		},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("results = %v, want both files", resultPaths(t, got))
	}
}

// An unknown tag inside a group must not take its sibling conditions with it.
func TestSearchByQuery_UnknownTagInGroupConstrainsSiblings(t *testing.T) {
	svc := setupSearchDB(t)

	got, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{
				Logic: "or",
				Conditions: []search.SearchCondition{
					{Type: "tag", Op: "has", Value: "ghost"},
					{Type: "filename", Op: "contains", Value: "b."},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(got) != 1 || got[0].File.FilePath != "b.jpg" {
		t.Fatalf("results = %v, want [b.jpg]", resultPaths(t, got))
	}
}

func TestSearchByQuery_UnknownTagValue_ReturnsNoFiles(t *testing.T) {
	svc := setupSearchDB(t)

	got, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "tag_value", Op: "has", Tag: "ghost", Value: "x"},
		},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("results = %v, want none", resultPaths(t, got))
	}
}

// A malformed operand is the caller's mistake and has to come back as an
// error rather than an unconstrained query.
func TestSearchByQuery_BadDate_IsAnError(t *testing.T) {
	svc := setupSearchDB(t)

	_, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "date", Op: "gt", Value: "not-a-date"},
		},
	})
	if err == nil {
		t.Fatal("expected an error for an unparseable date, got nil")
	}
}

func TestSearchByQuery_EmptyExtList_IsAnError(t *testing.T) {
	svc := setupSearchDB(t)

	_, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "ext", Op: "in", Value: []any{}},
		},
	})
	if err == nil {
		t.Fatal("expected an error for an empty extension list, got nil")
	}
}

// Guards the happy paths the rejections above must not break.
func TestSearchByQuery_KnownConditionsFilter(t *testing.T) {
	svc := setupSearchDB(t)

	got, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "tag", Op: "has", Value: "tmp"},
		},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(got) != 1 || got[0].File.FilePath != "a.jpg" {
		t.Fatalf("tagged results = %v, want [a.jpg]", resultPaths(t, got))
	}

	got, err = svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "ext", Op: "in", Value: []any{"jpg"}},
			{Type: "size", Op: "gt", Value: float64(15)},
		},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(got) != 1 || got[0].File.FilePath != "b.jpg" {
		t.Fatalf("size results = %v, want [b.jpg]", resultPaths(t, got))
	}
}

// Paged search must return both an accurate total and the requested page rows
// from the same query build, not a count-shaped second execution.
func TestSearchByQueryPaged_TotalAndRows(t *testing.T) {
	svc := setupSearchDB(t)

	files, total, err := svc.SearchByQueryPaged(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "filename", Op: "contains", Value: ".jpg"},
		},
	}, 1, 1)
	if err != nil {
		t.Fatalf("paged search: %v", err)
	}
	if total != 2 {
		t.Fatalf("total = %d, want 2", total)
	}
	if got := resultPaths(t, files); len(got) != 1 || got[0] != "b.jpg" {
		t.Fatalf("page = %v, want [b.jpg]", got)
	}
}

// A leaf op must belong to its own type's op set, and an explicitly empty
// condition group is malformed rather than a leaf with a blank type. Size
// operands may arrive as Go ints, not only as decoded JSON numbers.
func TestValidateQuery_TypeOpMatrixAndEmptyGroup(t *testing.T) {
	svc := setupSearchDB(t)

	if _, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "tag", Op: "gt", Value: "x"},
		},
	}); err == nil {
		t.Fatal("search {type:tag op:gt} = nil error, want the tag op whitelist to reject it")
	}

	if _, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Logic: "and", Conditions: []search.SearchCondition{}},
		},
	}); err == nil {
		t.Fatal("search with an empty condition group = nil error, want it rejected")
	}

	for _, value := range []any{int(15), int64(15)} {
		got, err := svc.SearchByQuery(search.SearchQuery{
			Logic: "and",
			Conditions: []search.SearchCondition{
				{Type: "size", Op: "gt", Value: value},
			},
		})
		if err != nil {
			t.Fatalf("search size gt %T: %v", value, err)
		}
		if paths := resultPaths(t, got); len(paths) != 1 || paths[0] != "b.jpg" {
			t.Fatalf("size gt %T matched %v, want [b.jpg]", value, paths)
		}
	}
}

func TestSearchByQuery_EscapesLikeWildcards(t *testing.T) {
	db := testdb.New(t)
	must(t, db, &model.File{FilePath: "a_b.jpg", FileName: "a_b.jpg", FileSize: 10, FileType: "image/jpeg"})
	must(t, db, &model.File{FilePath: "axb.jpg", FileName: "axb.jpg", FileSize: 10, FileType: "image/jpeg"})
	must(t, db, &model.File{FilePath: "100%done.txt", FileName: "100%done.txt", FileSize: 10, FileType: "text/plain"})
	svc := newSearchService(db)

	got, err := svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "filename", Op: "contains", Value: "a_b"},
		},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if paths := resultPaths(t, got); len(paths) != 1 || paths[0] != "a_b.jpg" {
		t.Fatalf("underscore search = %v, want [a_b.jpg]", paths)
	}

	got, err = svc.SearchByQuery(search.SearchQuery{
		Logic: "and",
		Conditions: []search.SearchCondition{
			{Type: "filename", Op: "contains", Value: "100%"},
		},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if paths := resultPaths(t, got); len(paths) != 1 || paths[0] != "100%done.txt" {
		t.Fatalf("percent search = %v, want [100%%done.txt]", paths)
	}
}

func TestSearchByQuery_InvalidStructureIsInvalidError(t *testing.T) {
	svc := setupSearchDB(t)

	_, _, err := svc.SearchByQueryPaged(search.SearchQuery{Logic: "xor"}, 0, 10)
	if !errors.Is(err, serr.Invalid) {
		t.Fatalf("invalid logic = %v, want serr.Invalid", err)
	}
}

func TestSearchByQuery_EnforcesQueryLimits(t *testing.T) {
	svc := setupSearchDB(t)
	leaf := search.SearchCondition{Type: "filename", Op: "contains", Value: "a"}
	many := func(n int) []search.SearchCondition {
		out := make([]search.SearchCondition, n)
		for i := range out {
			out[i] = leaf
		}
		return out
	}
	group := func(logic string, conditions ...search.SearchCondition) search.SearchCondition {
		return search.SearchCondition{Logic: logic, Conditions: conditions}
	}
	orGroup := func(n int) search.SearchCondition { return group("or", many(n)...) }
	deep := leaf
	for i := 0; i < constant.SearchMaxDepth+1; i++ {
		deep = group("and", deep)
	}
	for _, q := range []search.SearchQuery{
		{Logic: "and", Conditions: []search.SearchCondition{
			orGroup(2), orGroup(2), orGroup(2), orGroup(2), orGroup(2), orGroup(2), orGroup(2),
		}},
		{Logic: "or", Conditions: many(constant.SearchMaxTerms + 1)},
	} {
		if _, _, err := svc.SearchByQueryPaged(q, 0, 10); err != nil {
			t.Fatalf("shallow query rejected: %v", err)
		}
	}
	deepRows := append([]search.SearchCondition{orGroup(2), orGroup(2)}, many(constant.SearchMaxRows/4)...)
	for _, q := range []search.SearchQuery{
		{Logic: "and", Conditions: []search.SearchCondition{deep}},
		{Logic: "and", Conditions: []search.SearchCondition{group("and", group("or", many(constant.SearchMaxTerms+1)...))}},
		{Logic: "and", Conditions: many(constant.SearchMaxRows + 1)},
		{Logic: "and", Conditions: []search.SearchCondition{group("and", deepRows...)}},
	} {
		if _, _, err := svc.SearchByQueryPaged(q, 0, 10); !errors.Is(err, serr.Invalid) {
			t.Fatalf("query = %v, want serr.Invalid", err)
		}
	}
}

// 数据库故障不是客户端错误：把仓储/服务层的查询失败统一裹成 serr.Invalid 会让
// 真实故障在 WebUI 上变成 400。
func TestSearchByQuery_InfraFailureIsNotInvalid(t *testing.T) {
	db := testdb.New(t)
	svc := newSearchService(db)
	if err := db.Migrator().DropTable(&model.Tag{}); err != nil {
		t.Fatalf("drop tags: %v", err)
	}

	_, _, err := svc.SearchByQueryPaged(search.SearchQuery{
		Logic:      "and",
		Conditions: []search.SearchCondition{{Type: "tag", Op: "has", Value: "猫"}},
	}, 0, 10)
	if err == nil {
		t.Fatal("tags 表缺失时应返回错误")
	}
	if errors.Is(err, serr.Invalid) {
		t.Fatalf("数据库故障被当成客户端错误: %v", err)
	}
}

func filenameQuery(keyword string) search.SearchQuery {
	return search.SearchQuery{Logic: "and", Conditions: []search.SearchCondition{
		{Type: "filename", Op: "contains", Value: keyword},
	}}
}

// TestSearchByQuery_FillsValMap pins the field the CLI search output reads:
// each matched tag carries its applied values, not just its name.
func TestSearchByQuery_FillsValMap(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)

	file, err := repoFile.NewRepository(db).Create().SetPath("pics/cat.jpg").SetName("cat.jpg").Exec()
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	cat, err := a.Category.AddCategory("动物", "")
	if err != nil {
		t.Fatalf("AddCategory: %v", err)
	}
	tag, err := a.Tag.AddTag(cat.CategoryID, "猫", "", 0)
	if err != nil {
		t.Fatalf("AddTag: %v", err)
	}
	if err := a.File.TagFile(file.FilePath, tag.TagID, "橘色"); err != nil {
		t.Fatalf("TagFile: %v", err)
	}

	results, err := a.Search.SearchByQuery(filenameQuery("cat"))
	if err != nil {
		t.Fatalf("SearchByQuery: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("匹配 %d 个文件, want 1", len(results))
	}
	got := results[0].ValMap[tag.TagID]
	if len(got) != 1 || got[0] != "橘色" {
		t.Errorf("ValMap[%d] = %v, want [橘色]", tag.TagID, got)
	}
	if len(results[0].Tags) != 1 || results[0].Tags[0].TagID != tag.TagID {
		t.Errorf("Tags = %+v, want 一条「猫」", results[0].Tags)
	}
}

// TestSearchByQuery_KeepsValuesInDefaultGroup pins the isolation the listing
// needs: a value belongs to a group, so a tag the default group left empty
// must not borrow the value from another group.
func TestSearchByQuery_KeepsValuesInDefaultGroup(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)

	file, err := repoFile.NewRepository(db).Create().SetPath("pics/cat.jpg").SetName("cat.jpg").Exec()
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	cat, err := a.Category.AddCategory("动物", "")
	if err != nil {
		t.Fatalf("AddCategory: %v", err)
	}
	tag, err := a.Tag.AddTag(cat.CategoryID, "猫", "", 0)
	if err != nil {
		t.Fatalf("AddTag: %v", err)
	}
	// The default group must exist: with no default group the batch lookup
	// short-circuits before its SQL, and the test would not exercise the guard.
	if err := a.File.TagFile(file.FilePath, tag.TagID, ""); err != nil {
		t.Fatalf("TagFile (default group): %v", err)
	}
	group, err := a.File.CreateGroup(file.FilePath, "活动")
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if err := a.File.TagFileToGroup(file.FilePath, tag.TagID, "蓝色", group.GroupID); err != nil {
		t.Fatalf("TagFileToGroup: %v", err)
	}

	results, err := a.Search.SearchByQuery(filenameQuery("cat"))
	if err != nil {
		t.Fatalf("SearchByQuery: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("匹配 %d 个文件, want 1", len(results))
	}
	if got := results[0].ValMap[tag.TagID]; len(got) != 0 {
		t.Errorf("默认组 ValMap[%d] = %v, want 空（非默认组的值不得串入）", tag.TagID, got)
	}

	_, _, valMap, err := a.File.GetFileInfo(file.FilePath)
	if err != nil {
		t.Fatalf("GetFileInfo: %v", err)
	}
	if values := valMap[tag.TagID]; len(values) != 0 {
		t.Errorf("GetFileInfo ValMap[%d] = %v, want 空（非默认组的值不得串入）", tag.TagID, values)
	}
}
