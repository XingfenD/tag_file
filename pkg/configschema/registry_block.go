package configschema

import (
	"fmt"
	"sort"
	"sync"
)

// Registry holds config blocks for one composition root. It is explicit: callers
// pass it to the services that read the schema, so block registration no longer
// depends on package init order.
type Registry struct {
	mu     sync.Mutex
	blocks map[string]ConfigBlockDescriptor
	fields map[string]*InputBoxDescriptor
}

func NewRegistry(blocks ...ConfigBlockDescriptor) *Registry {
	r := &Registry{
		blocks: map[string]ConfigBlockDescriptor{},
		fields: map[string]*InputBoxDescriptor{},
	}
	for _, b := range blocks {
		r.RegisterBlock(b)
	}
	return r
}

// defaultRegistry backs the package-level helpers kept for tests and small
// tools. The composition root uses it explicitly via DefaultRegistry and
// EnsureBlocks; no init() registers into it.
var defaultRegistry = NewRegistry()

// DefaultRegistry is the process-wide registry shared by the app and tests that
// register fixture blocks.
func DefaultRegistry() *Registry { return defaultRegistry }

// EnsureBlocks registers each block unless its id is already present. Re-running
// it with the same declarations is a no-op, so every app.New can call it.
func (r *Registry) EnsureBlocks(blocks ...ConfigBlockDescriptor) {
	for _, b := range blocks {
		r.mu.Lock()
		_, ok := r.blocks[b.ID]
		r.mu.Unlock()
		if !ok {
			r.RegisterBlock(b)
		}
	}
}

// RegisterBlock registers one block and self-checks every descriptor. Duplicate
// ids, duplicate keys, invalid descriptors and invalid defaults are code errors,
// so they panic at composition time rather than silently overwrite at runtime.
func (r *Registry) RegisterBlock(b ConfigBlockDescriptor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.registerLocked(b)
}

func (r *Registry) registerLocked(b ConfigBlockDescriptor) {
	if _, ok := r.blocks[b.ID]; ok {
		panic(fmt.Sprintf("schema: 配置块 %q 重复注册", b.ID))
	}

	// Validate the whole block before writing anything: no half-registered state.
	seen := make(map[string]bool, len(b.InputBoxDescriptorList))
	for _, d := range b.InputBoxDescriptorList {
		if d == nil {
			panic(fmt.Sprintf("schema: 配置块 %q 含 nil 描述符", b.ID))
		}
		if err := validateDescriptor(*d); err != nil {
			panic(fmt.Sprintf("schema: 配置键 %q 描述符非法: %v", d.Key, err))
		}
		if err := Validate(*d, d.Default); err != nil {
			panic(fmt.Sprintf("schema: 配置键 %q 的默认值 %q 非法: %v", d.Key, d.Default, err))
		}
		if seen[d.Key] {
			panic(fmt.Sprintf("schema: 配置键 %q 重复注册", d.Key))
		}
		if _, ok := r.fields[d.Key]; ok {
			panic(fmt.Sprintf("schema: 配置键 %q 重复注册", d.Key))
		}
		seen[d.Key] = true
	}

	// The registry holds shallow copies: descriptors are decoupled from the
	// caller, while nested constraint pointers and Options slices stay shared.
	// Declarations are read-only after registration.
	list := make([]*InputBoxDescriptor, 0, len(b.InputBoxDescriptorList))
	for _, d := range b.InputBoxDescriptorList {
		cp := *d
		list = append(list, &cp)
		r.fields[d.Key] = &cp
	}
	r.blocks[b.ID] = ConfigBlockDescriptor{
		ID:                     b.ID,
		Title:                  b.Title,
		Order:                  b.Order,
		InputBoxDescriptorList: list,
	}
}

// Lookup finds a descriptor by config key. The pointer is owned by the registry;
// callers must treat it as read-only.
func (r *Registry) Lookup(key string) (*InputBoxDescriptor, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.fields[key]
	return d, ok
}

// Blocks returns every block ordered by Order, then ID; descriptors inside a
// block keep declaration order, which is the settings page layout order.
func (r *Registry) Blocks() []ConfigBlockDescriptor {
	r.mu.Lock()
	defer r.mu.Unlock()

	blocks := make([]ConfigBlockDescriptor, 0, len(r.blocks))
	for _, b := range r.blocks {
		blocks = append(blocks, copyBlock(b))
	}
	sort.Slice(blocks, func(i, j int) bool {
		if blocks[i].Order != blocks[j].Order {
			return blocks[i].Order < blocks[j].Order
		}
		return blocks[i].ID < blocks[j].ID
	})
	return blocks
}

// BlockOf returns a copy of one block, or nil when unknown.
func (r *Registry) BlockOf(id string) *ConfigBlockDescriptor {
	r.mu.Lock()
	defer r.mu.Unlock()

	b, ok := r.blocks[id]
	if !ok {
		return nil
	}
	cp := copyBlock(b)
	return &cp
}

// All returns every descriptor ordered by key, for seeding.
func (r *Registry) All() []*InputBoxDescriptor {
	r.mu.Lock()
	defer r.mu.Unlock()

	boxes := make([]*InputBoxDescriptor, 0, len(r.fields))
	for _, d := range r.fields {
		boxes = append(boxes, d)
	}
	sort.Slice(boxes, func(i, j int) bool {
		return boxes[i].Key < boxes[j].Key
	})
	return boxes
}

// copyBlock copies the block shell and keeps the descriptor order; descriptor
// pointers remain the registry's read-only instances.
func copyBlock(b ConfigBlockDescriptor) ConfigBlockDescriptor {
	list := make([]*InputBoxDescriptor, len(b.InputBoxDescriptorList))
	copy(list, b.InputBoxDescriptorList)
	return ConfigBlockDescriptor{
		ID:                     b.ID,
		Title:                  b.Title,
		Order:                  b.Order,
		InputBoxDescriptorList: list,
	}
}

// Package-level helpers delegate to DefaultRegistry for tests and tools that
// share the process-wide block set.
func RegisterBlock(b ConfigBlockDescriptor) {
	defaultRegistry.RegisterBlock(b)
}

func Lookup(key string) (*InputBoxDescriptor, bool) {
	return defaultRegistry.Lookup(key)
}

func Blocks() []ConfigBlockDescriptor {
	return defaultRegistry.Blocks()
}

func BlockOf(id string) *ConfigBlockDescriptor {
	return defaultRegistry.BlockOf(id)
}

func All() []*InputBoxDescriptor {
	return defaultRegistry.All()
}

type testCleanup interface {
	Helper()
	Cleanup(func())
}

// RegisterBlockForTest registers b on this registry and restores the previous
// maps when the test ends.
func (r *Registry) RegisterBlockForTest(t testCleanup, b ConfigBlockDescriptor) {
	t.Helper()
	r.mu.Lock()
	blocks := make(map[string]ConfigBlockDescriptor, len(r.blocks))
	for k, v := range r.blocks {
		blocks[k] = v
	}
	fields := make(map[string]*InputBoxDescriptor, len(r.fields))
	for k, v := range r.fields {
		fields[k] = v
	}
	r.mu.Unlock()
	t.Cleanup(func() {
		r.mu.Lock()
		r.blocks = blocks
		r.fields = fields
		r.mu.Unlock()
	})
	r.RegisterBlock(b)
}

// RegisterBlockForTest delegates to the default registry.
func RegisterBlockForTest(t testCleanup, b ConfigBlockDescriptor) {
	defaultRegistry.RegisterBlockForTest(t, b)
}
