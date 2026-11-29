package file_test

import (
	"sort"
	"testing"
)

// The single-level expand must honour the same scan_exclude rules as a scan:
// a directory listing that suggests a file the scanner would skip turns the
// tree into a second, drifting definition of what belongs in the workspace.
func TestExpandDirAppliesConfiguredScanExclude(t *testing.T) {
	setupWorkspace(t)
	touch(t, "media/keep.jpg")
	touch(t, "media/secret.jpg")
	touch(t, "media/.hidden.jpg")

	if err := wsApp.Config.Set("scan_exclude", `["^secret","^\\."]`); err != nil {
		t.Fatalf("set scan_exclude: %v", err)
	}

	contents, err := workspaceSvc(t).ExpandDir("media")
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	var names []string
	for _, u := range contents.Unindexed {
		names = append(names, u.Name)
	}
	sort.Strings(names)
	if len(names) != 1 || names[0] != "keep.jpg" {
		t.Errorf("unindexed = %v, want [keep.jpg] (secret and hidden excluded)", names)
	}
}

// Expanding a directory and scanning it must agree on a file's type, because
// both feed the same media-kind decision downstream.
func TestExpandDirAgreesWithScanOnFileType(t *testing.T) {
	setupWorkspace(t)
	touch(t, "media/a.mkv")

	if _, err := workspaceSvc(t).ScanDirectoryOptions("media", true); err != nil {
		t.Fatalf("scan: %v", err)
	}
	touch(t, "media/b.mkv")

	contents, err := workspaceSvc(t).ExpandDir("media")
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	var unindexed string
	for _, u := range contents.Unindexed {
		if u.Name == "b.mkv" {
			unindexed = u.Type
		}
	}
	var stored string
	for _, f := range contents.Indexed {
		if f.FileName == "a.mkv" {
			stored = f.FileType
		}
	}
	if stored == "" {
		t.Fatalf("scan did not index a.mkv: %+v", contents.Indexed)
	}
	if unindexed != stored {
		t.Errorf("expand type %q != scan type %q for the same extension", unindexed, stored)
	}
}
