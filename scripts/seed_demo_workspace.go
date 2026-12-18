package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/bootstrap"
	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "用法: seed_demo_workspace <workspace>")
		os.Exit(1)
	}
	workspace, err := filepath.Abs(os.Args[1])
	if err != nil {
		fail(err)
	}
	dbPath := filepath.Join(workspace, ".tagfile", "tagfile.db")
	db, err := bootstrap.InitDBAt(dbPath)
	if err != nil {
		fail(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}
	application := app.New(db, app.WithWorkspace(workspace, filepath.Dir(dbPath)))
	aiRepo := repoAI.NewRepository(db)
	now := time.Now()

	fileID := func(path string) uint {
		f, err := application.File.FindByPath(path)
		if err != nil {
			fail(err)
		}
		return f.FileID
	}
	tagID := func(category, name string) *uint {
		cat, err := application.Category.FindByName(category)
		if err != nil {
			fail(err)
		}
		if cat == nil {
			fail(fmt.Errorf("demo seed: category %s not found", category))
		}
		tag, err := application.Tag.FindTagInCategory(cat.CategoryID, name)
		if err != nil {
			fail(err)
		}
		if tag == nil {
			fail(fmt.Errorf("demo seed: tag %s/%s not found", category, name))
		}
		id := tag.TagID
		return &id
	}
	createTask := func(fileID uint, status, errMsg string, frameCount int, sourceTaskID uint) *model.AITask {
		task := &model.AITask{
			FileID:       fileID,
			Status:       status,
			Error:        errMsg,
			FrameCount:   frameCount,
			SourceTaskID: sourceTaskID,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := aiRepo.CreateTask(task); err != nil {
			fail(err)
		}
		return task
	}
	addPending := func(task *model.AITask, fileID uint, category, tag, value, finalTag string, matched *uint) {
		if finalTag == "" {
			finalTag = tag
		}
		item := model.AISuggestion{
			TaskID:            task.TaskID,
			FileID:            fileID,
			CategoryName:      category,
			TagName:           tag,
			TagValue:          value,
			FinalCategoryName: category,
			FinalTagName:      finalTag,
			FinalValue:        value,
			MatchedTagID:      matched,
			ReviewStatus:      "pending",
			CreatedAt:         now,
		}
		if err := aiRepo.CreateSuggestions([]model.AISuggestion{item}); err != nil {
			fail(err)
		}
	}
	addApproved := func(task *model.AITask, fileID uint, category, tag, value string, matched *uint) {
		item := model.AISuggestion{
			TaskID:            task.TaskID,
			FileID:            fileID,
			CategoryName:      category,
			TagName:           tag,
			TagValue:          value,
			FinalCategoryName: category,
			FinalTagName:      tag,
			FinalValue:        value,
			MatchedTagID:      matched,
			ApprovedTagID:     matched,
			ReviewStatus:      "approved",
			ReviewedAt:        &now,
			CreatedAt:         now,
		}
		if err := aiRepo.CreateSuggestions([]model.AISuggestion{item}); err != nil {
			fail(err)
		}
	}

	type fileSeed struct {
		path       string
		frameCount int
		pending    func(task *model.AITask, fileID uint)
		approved   func(task *model.AITask, fileID uint)
	}
	cat := tagID("内容主体", "猫")
	dog := tagID("内容主体", "狗")
	scenery := tagID("内容主体", "风景")
	person := tagID("内容主体", "人物")
	indoor := tagID("画面属性", "室内")
	outdoor := tagID("画面属性", "户外")
	night := tagID("画面属性", "夜景")

	seeds := []fileSeed{
		{
			path: "photos/cat-british.png", frameCount: 4,
			pending: func(task *model.AITask, fid uint) {
				addPending(task, fid, "内容主体", "猫", "英短", "", cat)
				addPending(task, fid, "画面属性", "室内", "", "", indoor)
				addPending(task, fid, "画面属性", "逆光", "", "", nil)
			},
		},
		{
			path: "photos/cat-ragdoll.png", frameCount: 5,
			pending: func(task *model.AITask, fid uint) {
				addPending(task, fid, "内容主体", "猫", "布偶", "", cat)
				addPending(task, fid, "画面属性", "俯拍", "", "", nil)
				addPending(task, fid, "内容主体", "毛绒", "", "", nil)
			},
		},
		{
			path: "photos/dog-husky.png", frameCount: 3,
			pending: func(task *model.AITask, fid uint) {
				addPending(task, fid, "内容主体", "狗", "哈士奇", "", dog)
				addPending(task, fid, "画面属性", "户外", "", "", outdoor)
				addPending(task, fid, "画面属性", "雪地", "", "", nil)
			},
		},
		{
			path: "photos/sunset-beach.png", frameCount: 4,
			pending: func(task *model.AITask, fid uint) {
				addPending(task, fid, "内容主体", "风景", "", "", scenery)
				addPending(task, fid, "画面属性", "户外", "海边", "", outdoor)
				addPending(task, fid, "画面属性", "黄昏", "", "", nil)
			},
		},
		{
			path: "photos/street-night.png", frameCount: 6,
			pending: func(task *model.AITask, fid uint) {
				addPending(task, fid, "画面属性", "夜景", "", "", night)
				addPending(task, fid, "画面属性", "霓虹", "", "霓虹灯", nil)
				addPending(task, fid, "画面属性", "车流", "", "", nil)
			},
		},
		{
			path: "videos/cat-playing.mp4", frameCount: 8,
			pending: func(task *model.AITask, fid uint) {
				addPending(task, fid, "内容主体", "猫", "", "", cat)
				addPending(task, fid, "画面属性", "跳跃", "", "", nil)
			},
		},
		{
			path: "inbox/portrait-window.png", frameCount: 3,
			approved: func(task *model.AITask, fid uint) {
				addApproved(task, fid, "内容主体", "人物", "", person)
			},
			pending: func(task *model.AITask, fid uint) {
				addPending(task, fid, "画面属性", "室内", "", "", indoor)
			},
		},
	}

	for _, seed := range seeds {
		fid := fileID(seed.path)
		task := createTask(fid, "done", "", seed.frameCount, 0)
		if seed.approved != nil {
			seed.approved(task, fid)
		}
		if seed.pending != nil {
			seed.pending(task, fid)
		}
	}

	failedFID := fileID("videos/timelapse-city.mp4")
	createTask(failedFID, "failed", "抽帧失败: 视频时长过短", 0, 0)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "demo seed:", err)
	os.Exit(1)
}
