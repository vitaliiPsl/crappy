package tools

import (
	"fmt"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type timedTools struct {
	kit.ToolSet
	timeout *Timeout
}

func (s *timedTools) Register(tools ...kit.Tool) error {
	timed := make([]kit.Tool, len(tools))
	for i, tool := range tools {
		wrapped, err := s.timeout.Wrap(tool)
		if err != nil {
			return fmt.Errorf("add timeout to %q: %w", tool.Definition().Name, err)
		}

		timed[i] = wrapped
	}

	return s.ToolSet.Register(timed...)
}
