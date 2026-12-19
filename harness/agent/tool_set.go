package agent

import (
	"fmt"
	"slices"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/x/toolset"
)

var _ kit.ToolSet = (*ToolSet)(nil)

// ToolMiddleware also runs during inspection. Preserve names and defer side
// effects until invocation.
type ToolMiddleware func(BuildContext, kit.Tool) (kit.Tool, error)

type ToolSet struct {
	registry   *toolset.Set
	build      BuildContext
	middleware []ToolMiddleware
}

func NewToolSet(build BuildContext, middleware ...ToolMiddleware) *ToolSet {
	return &ToolSet{registry: toolset.New(), build: build, middleware: middleware}
}

func (s *ToolSet) Register(tools ...kit.Tool) error {
	if len(s.middleware) == 0 {
		return s.registry.Register(tools...)
	}

	prepared := make([]kit.Tool, len(tools))
	for i, tool := range tools {
		for _, wrap := range slices.Backward(s.middleware) {
			wrapped, err := wrap(s.build, tool)
			if err != nil {
				return fmt.Errorf("wrap tool %q: %w", tools[i].Definition().Name, err)
			}

			tool = wrapped
		}

		prepared[i] = tool
	}

	return s.registry.Register(prepared...)
}

func (s *ToolSet) Tools() []kit.Tool {
	return s.registry.Tools()
}

func (s *ToolSet) Lookup(name string) (kit.Tool, bool) {
	return s.registry.Lookup(name)
}
