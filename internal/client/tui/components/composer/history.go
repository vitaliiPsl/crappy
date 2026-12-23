package composer

const historyLimit = 50

type history struct {
	entries []string
	offset  int
	draft   string
}

func (h *history) add(text string) {
	if len(h.entries) == 0 || h.entries[len(h.entries)-1] != text {
		h.entries = append(h.entries, text)
	}

	if len(h.entries) > historyLimit {
		h.entries = h.entries[1:]
	}

	h.reset()
}

func (h *history) reset() {
	h.offset = 0
	h.draft = ""
}

func (m *Model) browseHistory(key string) bool {
	line := m.input.LineInfo()
	switch {
	case key == "up" && m.input.Line() == 0 && line.RowOffset == 0:
		return m.recall(m.history.offset + 1)
	case key == "down" && m.input.Line() == m.input.LineCount()-1 && line.RowOffset+1 == line.Height:
		return m.recall(m.history.offset - 1)
	}

	return false
}

func (m *Model) recall(offset int) bool {
	h := &m.history
	if offset < 0 || offset > len(h.entries) {
		return false
	}

	if h.offset == 0 {
		h.draft = m.Value()
	}

	h.offset = offset
	if offset == 0 {
		m.input.SetValue(h.draft)
	} else {
		m.input.SetValue(h.entries[len(h.entries)-offset])
	}

	return true
}
