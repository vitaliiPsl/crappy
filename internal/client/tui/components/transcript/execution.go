package transcript

import (
	"time"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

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

type execution struct {
	id      string
	status  executionStatus
	elapsed time.Duration

	history   []*entry
	stream    stream
	calls     map[string]callSite
	lastReply []kit.Content
}

func newExecution(id string) *execution {
	return &execution{id: id, stream: newStream(), calls: make(map[string]callSite)}
}

func (e *execution) append(message kit.Message) {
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

func (e *execution) pairResult(result kit.ToolResult) bool {
	original, found := e.calls[result.Call.ID]
	if !found {
		return false
	}

	result.Call = *original.call
	original.entry.message.Content[original.index] = kit.NewToolResultContent(result)
	original.entry.cachedWidth = 0

	return true
}

func (e *execution) finish(elapsed time.Duration) {
	e.stream.reset()
	e.status = executionFinished
	e.elapsed = elapsed
}
