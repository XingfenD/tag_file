package file_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/testdb"
	gormLogger "gorm.io/gorm/logger"
)

// 排除掉全部候选后，随机池应直接回退到整个 scope 并标记 exhausted，而不是先
// 对已知为空的集合发一次必然失败的查询。
type limitCounter struct {
	gormLogger.Interface
	mu sync.Mutex
	n  int
}

func (c *limitCounter) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	sql, _ := fc()
	if strings.Contains(sql, "LIMIT 1") {
		c.mu.Lock()
		c.n++
		c.mu.Unlock()
	}
}

func TestRandom_ExhaustedPoolDrawsFromWholeScope(t *testing.T) {
	db := testdb.New(t)
	f := model.File{FilePath: "a.jpg", FileName: "a.jpg", FileSize: 1, FileType: "image/jpeg"}
	if err := db.Create(&f).Error; err != nil {
		t.Fatal(err)
	}
	repo := repoFile.NewRepository(db)

	counter := &limitCounter{Interface: gormLogger.Default.LogMode(gormLogger.Silent)}
	previous := db.Logger
	db.Logger = counter
	t.Cleanup(func() { db.Logger = previous })

	pick, pool, err := repo.Random().Exclude([]uint{f.FileID}).Exec()
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if pick == nil || pick.FileID != f.FileID {
		t.Fatalf("pick = %+v, want the only file in the scope", pick)
	}
	if pool.Total != 1 || pool.Remaining != 0 || !pool.Exhausted {
		t.Errorf("pool = %+v, want total=1 remaining=0 exhausted=true", pool)
	}
	if counter.n != 1 {
		t.Errorf("LIMIT 1 查询 %d 次, want 1 (空池不该再发一次必败查询)", counter.n)
	}
}

// 「a/」不能把「ab/」也带进来；递归/直接子级两种语义都要在共享前缀下有正确边界。
func TestFindPathsUnder_SharedPrefixStaysInsideDirectory(t *testing.T) {
	db := testdb.New(t)
	for _, path := range []string{"a/1.jpg", "ab/2.jpg", "a/b/3.jpg", "中文/图.jpg"} {
		f := model.File{FilePath: path, FileName: path, FileSize: 1, FileType: "image/jpeg"}
		if err := db.Create(&f).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := repoFile.NewRepository(db)

	pathsOf := func(files []model.File) []string {
		out := make([]string, 0, len(files))
		for _, f := range files {
			out = append(out, f.FilePath)
		}
		return out
	}

	recursive, err := repo.FindPathsUnder("a/", true)
	if err != nil {
		t.Fatalf("recursive: %v", err)
	}
	if got := pathsOf(recursive); len(got) != 2 || got[0] != "a/1.jpg" || got[1] != "a/b/3.jpg" {
		t.Errorf("recursive a/ = %v, want [a/1.jpg a/b/3.jpg]", got)
	}

	direct, err := repo.FindPathsUnder("a/", false)
	if err != nil {
		t.Fatalf("direct: %v", err)
	}
	if got := pathsOf(direct); len(got) != 1 || got[0] != "a/1.jpg" {
		t.Errorf("direct a/ = %v, want [a/1.jpg]", got)
	}

	cjk, err := repo.FindPathsUnder("中文/", true)
	if err != nil {
		t.Fatalf("cjk: %v", err)
	}
	if got := pathsOf(cjk); len(got) != 1 || got[0] != "中文/图.jpg" {
		t.Errorf("cjk = %v, want [中文/图.jpg]", got)
	}

	// A prefix without the trailing slash must not widen into a sibling.
	normalized, err := repo.FindPathsUnder("a", true)
	if err != nil {
		t.Fatalf("no-slash prefix: %v", err)
	}
	if got := pathsOf(normalized); len(got) != 2 || got[0] != "a/1.jpg" || got[1] != "a/b/3.jpg" {
		t.Errorf("a = %v, want [a/1.jpg a/b/3.jpg]", got)
	}
}

type sqlCapture struct {
	gormLogger.Interface
	mu   sync.Mutex
	last string
}

func (c *sqlCapture) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	sql, _ := fc()
	if strings.Contains(sql, "FROM `files`") {
		c.mu.Lock()
		c.last = sql
		c.mu.Unlock()
	}
}

// 目录前缀查询必须走 file_path 索引，否则整棵目录树都要全表扫描。
func TestFindPathsUnder_UsesFilePathIndex(t *testing.T) {
	db := testdb.New(t)
	if err := db.Create(&model.File{FilePath: "a/1.jpg", FileName: "1.jpg"}).Error; err != nil {
		t.Fatal(err)
	}
	repo := repoFile.NewRepository(db)
	capture := &sqlCapture{Interface: gormLogger.Default.LogMode(gormLogger.Silent)}
	previous := db.Logger
	db.Logger = capture
	t.Cleanup(func() { db.Logger = previous })

	if _, err := repo.FindPathsUnder("a/", true); err != nil {
		t.Fatalf("FindPathsUnder: %v", err)
	}
	capture.mu.Lock()
	sql := capture.last
	capture.mu.Unlock()
	if sql == "" {
		t.Fatal("没有捕获到 files 查询")
	}

	var plan []struct {
		Detail string
	}
	if err := db.Raw("EXPLAIN QUERY PLAN " + sql).Scan(&plan).Error; err != nil {
		t.Fatalf("explain %q: %v", sql, err)
	}
	joined := ""
	for _, row := range plan {
		joined += row.Detail + "\n"
	}
	if !strings.Contains(joined, "SEARCH") {
		t.Errorf("query plan 没走索引:\n%s\nSQL: %s", joined, sql)
	}
}

func TestFind_WithoutSelectorReturnsError(t *testing.T) {
	repo := repoFile.NewRepository(testdb.New(t))

	if _, err := repo.Find().Exec(); err == nil {
		t.Fatal("Find().Exec() with no selector must return an error, not panic")
	}
}

// TagCnt 是展示用的非负计数：多减一次不能把它压成负数。
func TestIncrementTagCnt_ClampsAtZero(t *testing.T) {
	db := testdb.New(t)
	f := model.File{FilePath: "a.jpg", FileName: "a.jpg", TagCnt: 1}
	if err := db.Create(&f).Error; err != nil {
		t.Fatal(err)
	}
	repo := repoFile.NewRepository(db)

	if err := repo.IncrementTagCnt(f.FileID, -5); err != nil {
		t.Fatalf("IncrementTagCnt: %v", err)
	}
	var got model.File
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagCnt != 0 {
		t.Errorf("TagCnt = %d, want 0", got.TagCnt)
	}

	if err := repo.IncrementTagCnt(f.FileID, 2); err != nil {
		t.Fatalf("IncrementTagCnt(+2): %v", err)
	}
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagCnt != 2 {
		t.Errorf("TagCnt = %d, want 2", got.TagCnt)
	}
}
