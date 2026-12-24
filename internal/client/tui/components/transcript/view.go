package transcript

import "strings"

func (m *Model) render() string {
	width := max(m.viewport.Width(), 1)

	var sections []string

	add := func(text string) {
		if text != "" {
			sections = append(sections, text)
		}
	}

	for _, block := range m.blocks {
		if block.command != nil {
			add(m.renderEntry(block.command, width))

			continue
		}

		run := block.execution
		for _, item := range run.history {
			add(m.renderEntry(item, width))
		}

		if len(run.stream.content) > 0 {
			add(m.renderer.Stream(run.stream.content, width))
		}

		if run.status == executionFinished && run.elapsed > 0 {
			add(m.renderer.Duration(run.elapsed))
		}
	}

	if len(sections) == 0 {
		return m.renderer.Empty(width, m.viewport.Height())
	}

	return strings.Join(sections, "\n\n")
}

func (m *Model) renderEntry(item *entry, width int) string {
	if item.cachedWidth == width {
		return item.cachedText
	}

	if item.output != nil {
		item.cachedText = item.output(width)
	} else {
		item.cachedText = m.renderer.Message(item.message, width)
	}

	item.cachedWidth = width

	return item.cachedText
}
