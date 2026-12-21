package main

import (
	"errors"
	"strconv"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/service/category"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func runCLI(a *app.App, args ...string) error {
	cmd := newRootCmd(a)
	cmd.SetArgs(args)
	return cmd.Execute()
}

func TestNumericTagTarget(t *testing.T) {
	for _, tc := range []struct{ name, ref string }{
		{"alpha", "1"}, {"123", "123"}, {"1", "1"}, {"0", "0"}, {"18446744073709551616", "18446744073709551616"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := app.New(testdb.New(t))
			if err := runCLI(a, "category", "add", "A"); err != nil {
				t.Fatal(err)
			}
			if err := runCLI(a, "tag", "add", "A", tc.name); err != nil {
				t.Fatal(err)
			}
			if err := runCLI(a, "tag", "remove", tc.ref); err != nil {
				t.Fatal(err)
			}
			if _, err := a.Tag.ResolveTagIDByName(tc.name); !errors.Is(err, serr.NotFound) {
				t.Fatalf("lookup after delete: %v", err)
			}
		})
	}
}

func TestTagDisambiguation(t *testing.T) {
	a := app.New(testdb.New(t))
	must := func(args ...string) {
		t.Helper()
		if err := runCLI(a, args...); err != nil {
			t.Fatal(err)
		}
	}
	must("category", "add", "A")
	must("tag", "add", "A", "alpha")
	must("tag", "add", "A", "1")
	for _, args := range [][]string{
		{"tag", "remove", "1"}, {"tag", "value", "add", "1", "red"}, {"tag", "add", "A", "child", "--parent", "1"},
		{"file", "tag", "a b.jpg", "1"}, {"file", "group", "untag", "file", "g", "1"},
	} {
		err := runCLI(a, args...)
		var amb *tag.AmbiguousTagError
		if !errors.Is(err, serr.Invalid) || !errors.As(err, &amb) || len(amb.Candidates) != 2 {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if _, err := a.Tag.ResolveTagIDByName("child"); !errors.Is(err, serr.NotFound) {
		t.Fatalf("unexpected child: %v", err)
	}
	must("tag", "value", "add", "--tag-name", "1", "red")
	for _, id := range []uint{1, 2} {
		vals, err := a.Tag.ListTagValuesByID(id)
		if err != nil || id == 1 && len(vals) != 0 || id == 2 && (len(vals) != 1 || vals[0].Value != "red") {
			t.Fatalf("tag %d: %v %v", id, vals, err)
		}
	}
	must("tag", "add", "A", "child", "--parent", "1", "--parent-id", "2")
	child, err := a.Tag.FindByID(3)
	if err != nil || child.ParentID == nil || *child.ParentID != 2 {
		t.Fatalf("child: %v %v", child, err)
	}
	if err := runCLI(a, "tag", "remove", "alpha", "--tag-id", "2"); !errors.Is(err, serr.Invalid) {
		t.Fatalf("conflict: %v", err)
	}
	must("tag", "remove", "--tag-id", "1", "--", "1")
	must("tag", "remove", "--tag-name", "1")
}

func TestCategoryDisambiguation(t *testing.T) {
	a := app.New(testdb.New(t))
	for _, name := range []string{"A", "1"} {
		if _, err := a.Category.AddCategory(name, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"category", "remove", "1"}, {"tag", "add", "1", "child"}, {"tag", "list", "1"}} {
		err := runCLI(a, args...)
		var amb *category.AmbiguousCategoryError
		if !errors.Is(err, serr.Invalid) || !errors.As(err, &amb) || len(amb.Candidates) != 2 {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if err := runCLI(a, "category", "remove", "A", "--id", "2"); !errors.Is(err, serr.Invalid) {
		t.Fatalf("conflict: %v", err)
	}
	if err := runCLI(a, "category", "remove", "--category-name", "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Category.FindByID(1); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(a, "category", "remove", "1"); err != nil {
		t.Fatal(err)
	}
}

func TestDecimalTagID(t *testing.T) {
	a := app.New(testdb.New(t))
	c, err := a.Category.AddCategory("A", "")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 10; i++ {
		if _, err := a.Tag.AddTag(c.CategoryID, "t"+strconv.Itoa(i), "", 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := runCLI(a, "tag", "remove", "--tag-id", "invalid", "--tag-id", "8"); !errors.Is(err, serr.Invalid) {
		t.Fatalf("malformed ID: %v", err)
	}
	for _, id := range []string{"0", "0x8", "-1", "18446744073709551616"} {
		if err := runCLI(a, "tag", "remove", "--tag-id", id); !errors.Is(err, serr.Invalid) {
			t.Fatalf("id %s: %v", id, err)
		}
	}
	if err := runCLI(a, "tag", "remove", "--tag-id", "010"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Tag.FindByID(8); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Tag.FindByID(10); !errors.Is(err, serr.NotFound) {
		t.Fatalf("lookup: %v", err)
	}
}

func TestNumericReferenceIncludesEverySameNameTag(t *testing.T) {
	a := app.New(testdb.New(t))
	c, err := a.Category.AddCategory("A", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, parent := range []string{"left", "right"} {
		p, err := a.Tag.AddTag(c.CategoryID, parent, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.Tag.AddTag(c.CategoryID, "1", "", p.TagID); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		args  []string
		count int
	}{
		{[]string{"1"}, 3},
		{[]string{"--tag-name", "1"}, 2},
	} {
		err := runCLI(a, append([]string{"tag", "remove"}, tc.args...)...)
		var amb *tag.AmbiguousTagError
		if !errors.As(err, &amb) || len(amb.Candidates) != tc.count {
			t.Fatalf("%v: %v", tc.args, err)
		}
	}
	if err := runCLI(a, "tag", "remove", "1", "--tag-name", "left"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Tag.FindByID(1); !errors.Is(err, serr.NotFound) {
		t.Fatalf("lookup: %v", err)
	}
}

func TestParentSelectionInTargetCategory(t *testing.T) {
	a := app.New(testdb.New(t))
	for _, args := range [][]string{
		{"category", "add", "A"}, {"category", "add", "B"},
		{"tag", "add", "A", "alpha"}, {"tag", "add", "B", "1"},
		{"tag", "add", "A", "child", "--parent", "1"},
	} {
		if err := runCLI(a, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	childID, err := a.Tag.ResolveTagIDByName("child")
	if err != nil {
		t.Fatal(err)
	}
	parentID, err := a.Tag.ResolveTagIDByName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	checkParent := func(want uint) {
		t.Helper()
		child, err := a.Tag.FindByID(childID)
		if err != nil {
			t.Fatal(err)
		}
		if want == 0 && child.ParentID != nil || want != 0 && (child.ParentID == nil || *child.ParentID != want) {
			t.Fatalf("child %v, want parent %d", child, want)
		}
	}
	checkParent(parentID)
	if err := runCLI(a, "tag", "update", "child", "--parent-id", "00"); err != nil {
		t.Fatal(err)
	}
	checkParent(0)
	if err := runCLI(a, "tag", "update", "child", "--parent", "1"); err != nil {
		t.Fatal(err)
	}
	checkParent(parentID)
	if err := runCLI(a, "tag", "update", "child", "--parent-name", "alpha", "--parent-id", "0"); !errors.Is(err, serr.Invalid) {
		t.Fatalf("root with named parent: %v", err)
	}
	checkParent(parentID)
}
