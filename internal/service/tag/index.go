package tag

import (
	"sort"
	"strings"

	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/model"
)

// TagIndex is a per-operation index over one snapshot of tags. It resolves
// display roots (orphans, self references and broken cycles), sibling order and
// depth-capped display paths without touching the database; callers discard it
// when the operation ends.
type TagIndex struct {
	byID     map[uint]*model.Tag
	parent   map[uint]uint
	children map[uint][]uint
	roots    []uint
	paths    map[uint]string
}

// NewTagIndex indexes tags for one request or business operation. The input is
// not modified; display parent edges live only in the index.
func NewTagIndex(tags []model.Tag) *TagIndex {
	idx := &TagIndex{
		byID:     make(map[uint]*model.Tag, len(tags)),
		parent:   make(map[uint]uint, len(tags)),
		children: make(map[uint][]uint, len(tags)),
		paths:    make(map[uint]string, len(tags)),
	}
	ids := make([]uint, 0, len(tags))
	for i := range tags {
		t := tags[i]
		idx.byID[t.TagID] = &t
		ids = append(ids, t.TagID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	for _, id := range ids {
		t := idx.byID[id]
		if t.ParentID == nil {
			continue
		}
		p := *t.ParentID
		if p == id {
			continue
		}
		if _, ok := idx.byID[p]; !ok {
			continue
		}
		idx.parent[id] = p
	}
	idx.breakCycles(ids)

	for _, id := range ids {
		if p, ok := idx.parent[id]; ok {
			idx.children[p] = append(idx.children[p], id)
		} else {
			idx.roots = append(idx.roots, id)
		}
	}
	idx.sortSiblings(idx.roots)
	for p := range idx.children {
		idx.sortSiblings(idx.children[p])
	}
	return idx
}

// breakCycles detaches the parent edge of the smallest id in every cycle so the
// remaining edges form a forest and every node stays reachable as a temp root.
func (idx *TagIndex) breakCycles(ids []uint) {
	done := make(map[uint]bool, len(ids))
	for _, start := range ids {
		if done[start] {
			continue
		}
		var path []uint
		pos := make(map[uint]int)
		cur := start
		for {
			if done[cur] {
				break
			}
			if p, seen := pos[cur]; seen {
				minID := path[p]
				for _, n := range path[p+1:] {
					if n < minID {
						minID = n
					}
				}
				delete(idx.parent, minID)
				break
			}
			pos[cur] = len(path)
			path = append(path, cur)
			next, ok := idx.parent[cur]
			if !ok {
				break
			}
			cur = next
		}
		for _, n := range path {
			done[n] = true
		}
	}
}

func (idx *TagIndex) sortSiblings(ids []uint) {
	sort.Slice(ids, func(i, j int) bool {
		a, b := idx.byID[ids[i]], idx.byID[ids[j]]
		if a.TagName != b.TagName {
			return a.TagName < b.TagName
		}
		return a.TagID < b.TagID
	})
}

// Path returns the depth-capped display path of id, "?" for an id outside this
// index. Results are cached for the lifetime of the index.
func (idx *TagIndex) Path(id uint) string {
	if p, ok := idx.paths[id]; ok {
		return p
	}
	t, ok := idx.byID[id]
	if !ok {
		return "?"
	}
	names := []string{t.TagName}
	cur := id
	edges := 0
	truncated := false
	for {
		p, ok := idx.parent[cur]
		if !ok {
			break
		}
		if edges >= constant.TagDepthLimit {
			truncated = true
			break
		}
		names = append(names, idx.byID[p].TagName)
		cur = p
		edges++
	}
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}
	path := strings.Join(names, " / ")
	if truncated {
		path = "... / " + path
	}
	idx.paths[id] = path
	return path
}

// Paths resolves every requested id, keeping duplicates collapsed by id. Empty
// input returns nil.
func (idx *TagIndex) Paths(ids []uint) map[uint]string {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[uint]string, len(ids))
	for _, id := range ids {
		out[id] = idx.Path(id)
	}
	return out
}

// Tree assembles the indexed forest with each node carrying its display path.
func (idx *TagIndex) Tree() []TagTreeNode {
	nodes := make([]TagTreeNode, 0, len(idx.roots))
	var build func(id uint) TagTreeNode
	build = func(id uint) TagTreeNode {
		node := TagTreeNode{Tag: *idx.byID[id], Path: idx.Path(id)}
		for _, child := range idx.children[id] {
			node.Children = append(node.Children, build(child))
		}
		return node
	}
	for _, root := range idx.roots {
		nodes = append(nodes, build(root))
	}
	return nodes
}
