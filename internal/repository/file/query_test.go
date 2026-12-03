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
