package api

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

func TestFileItemOf_MapsEveryWireField(t *testing.T) {
	f := model.File{
		FileID: 7, FilePath: "a/b.jpg", FileName: "b.jpg",
		FileSize: 9, FileType: "image/jpeg", TagCnt: 3, TagDone: true,
	}

	got := fileItemOf(f)
	want := FileItem{
		ID: 7, Path: "a/b.jpg", Name: "b.jpg",
		Size: 9, Type: "image/jpeg", TagCnt: 3, TagDone: true,
	}
	if got != want {
		t.Errorf("fileItemOf = %+v, want %+v", got, want)
	}
}

func TestFileTagItemOf_MapsTagAndPath(t *testing.T) {
	got := fileTagItemOf(model.Tag{TagID: 4, TagName: "猫"}, "动物 / 猫")
	if got.TagID != 4 || got.TagName != "猫" || got.TagPath != "动物 / 猫" {
		t.Errorf("fileTagItemOf = %+v", got)
	}
}
