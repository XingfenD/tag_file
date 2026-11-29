package ai_test

import (
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

// fileSelects records every SELECT issued against one table during fn.
func fileSelects(t *testing.T, table string) *[]string {
	t.Helper()
	var sqls []string
	if err := testDB.Callback().Query().After("gorm:query").Register("test:capture_"+table, func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			sqls = append(sqls, tx.Statement.SQL.String())
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}
	return &sqls
}

// EnqueuePaths resolves the submitted paths in the database: the batch size
// must not decide how many file rows are read.
func TestEnqueuePathsFiltersFilesInSQL(t *testing.T) {
	setupTestDB(t)
	captureLogs(t)
	seedFile(t, "a.jpg")
	seedFile(t, "b.jpg")
	seedFile(t, "c.jpg")

	sqls := fileSelects(t, "files")
	if _, err := newAISvc().EnqueuePaths([]string{"a.jpg"}, true); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if len(*sqls) == 0 {
		t.Fatal("no files query observed")
	}
	for _, sql := range *sqls {
		if !strings.Contains(sql, "WHERE") {
			t.Errorf("file lookup ran without a filter: %s", sql)
		}
	}
}

// EnqueueDir likewise filters by directory in SQL, including the direct-children
// form that must not walk subdirectories.
func TestEnqueueDirFiltersFilesInSQL(t *testing.T) {
	setupTestDB(t)
	captureLogs(t)
	seedFile(t, "dir/a.jpg")
	seedFile(t, "dir/sub/b.jpg")
	seedFile(t, "other/c.jpg")

	sqls := fileSelects(t, "files")
	if _, err := newAISvc().EnqueueDir("dir", false, true); err != nil {
		t.Fatalf("enqueue dir: %v", err)
	}
	if len(*sqls) == 0 {
		t.Fatal("no files query observed")
	}
	for _, sql := range *sqls {
		if !strings.Contains(sql, "WHERE") {
			t.Errorf("directory lookup ran without a filter: %s", sql)
		}
	}
}

// The newest-task snapshot is grouped in SQL instead of pulled whole.
func TestEnqueueLatestTasksGroupsInSQL(t *testing.T) {
	setupTestDB(t)
	captureLogs(t)
	f := seedFile(t, "a.jpg")
	for i := 0; i < 3; i++ {
		if _, err := newAISvc().EnqueuePaths([]string{"a.jpg"}, false); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
		// Force the next pass to see a finished file so the loop keeps creating rows.
		testDB.Model(&model.AITask{}).Where("file_id = ?", f.FileID).Update("status", "done")
	}

	sqls := fileSelects(t, "ai_tasks")
	if _, err := newAISvc().EnqueuePaths([]string{"a.jpg"}, false); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if len(*sqls) == 0 {
		t.Fatal("no ai_tasks query observed")
	}
	grouped := false
	for _, sql := range *sqls {
		if strings.Contains(sql, "GROUP BY") && strings.Contains(sql, "MAX(task_id)") {
			grouped = true
		}
	}
	if !grouped {
		t.Errorf("newest-task snapshot did not group in SQL: %v", *sqls)
	}
}
