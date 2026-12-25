package transcript

import "github.com/vitaliiPsl/crappy-adk/kit"

type executionStatus int

const (
	executionRunning executionStatus = iota
	executionCompacting
	executionFinished
)

type callSite struct {
	call  *kit.ToolCall
	entry *entry
	index int
}

type run struct {
	id      string
	status  executionStatus
	reason  kit.FinishReason
	outcome string

	history   []*entry
	stream    stream
	calls     map[string]callSite
	lastReply []kit.Content
}

func newRun(id string) *run {
	return &run{id: id, stream: newStream(), calls: make(map[string]callSite)}
}

func (e *run) append(message kit.Message) {
	item := &entry{message: message}
	item.message.Content = make([]kit.Content, 0, len(message.Content))

	for _, part := range message.Content {
		switch part.Type {
		case kit.ContentTypeSummary:
			continue
		case kit.ContentTypeToolCall:
			if call := part.ToolCall; call != nil && call.ID != "" {
				e.calls[call.ID] = callSite{call: call, entry: item, index: len(item.message.Content)}
			}
		case kit.ContentTypeToolResult:
			if part.ToolResult != nil && e.pairResult(*part.ToolResult) {
				continue
			}
		}

		item.message.Content = append(item.message.Content, part)
	}

	if message.Role == kit.RoleModel {
		e.stream.reset()
		e.lastReply = item.message.Content
	}

	if len(item.message.Content) > 0 {
		e.history = append(e.history, item)
	}
}

func (e *run) pairResult(result kit.ToolResult) bool {
	original, found := e.calls[result.Call.ID]
	if !found {
		return false
	}

	result.Call = *original.call
	original.entry.message.Content[original.index] = kit.NewToolResultContent(result)
	original.entry.cachedWidth = 0

	return true
}
