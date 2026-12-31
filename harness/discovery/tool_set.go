package discovery

import (
	"sync"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type deferredTool struct{ kit.Tool }

// Defer hides the tool's schema until loaded when discovery is enabled.
func Defer(tool kit.Tool) kit.Tool {
	return deferredTool{tool}
}

type ToolSet struct {
	registry kit.ToolSet
	entries  []entry
	byName   map[string]entry
	hidden   map[string]bool
	mu       sync.RWMutex
}

var _ kit.ToolSet = (*ToolSet)(nil)

func NewToolSet(registry kit.ToolSet) *ToolSet {
	return &ToolSet{
		registry: registry,
		byName:   make(map[string]entry),
		hidden:   make(map[string]bool),
	}
}

func (s *ToolSet) Register(tools ...kit.Tool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.registry.Register(tools...); err != nil {
		return err
	}

	for _, tool := range tools {
		if _, deferred := tool.(deferredTool); !deferred {
			continue
		}

		name := tool.Definition().Name
		prepared, _ := s.registry.Lookup(name)
		item := newEntry(prepared.Definition())
		s.entries = append(s.entries, item)
		s.byName[name] = item
		s.hidden[name] = true
	}

	return nil
}

func (s *ToolSet) Tools() []kit.Tool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var exposed []kit.Tool
	for _, tool := range s.registry.Tools() {
		if !s.hidden[tool.Definition().Name] {
			exposed = append(exposed, tool)
		}
	}

	return exposed
}

func (s *ToolSet) Lookup(name string) (kit.Tool, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.registry.Lookup(name)
}
