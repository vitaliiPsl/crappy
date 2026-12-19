package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/execution"
)

var errUnrecordedToolResult = errors.New("tool result was not recorded before execution ended; the tool may have changed external state, so verify it before retrying")

func recoverExecution(ctx context.Context, params execution.ExecuteParams) ([]kit.Message, bool, error) {
	var input kit.Message
	if err := json.Unmarshal(params.Input, &input); err != nil {
		return nil, false, fmt.Errorf("decode agent input: %w", err)
	}

	latest, found, err := params.Entries.Latest(ctx, params.SessionID, MessageEntryType)
	if err != nil {
		return nil, false, fmt.Errorf("read execution history: %w", err)
	}

	if !found {
		return []kit.Message{input}, false, nil
	}

	resuming := latest.ExecutionID == params.ExecutionID
	if resuming {
		finished, err := recoverFinish(ctx, params)
		if err != nil || finished {
			return nil, finished, err
		}
	}

	var message kit.Message
	if err := json.Unmarshal(latest.Payload, &message); err != nil {
		return nil, false, fmt.Errorf("decode latest message: %w", err)
	}

	hasToolCalls := message.Role == kit.RoleModel && len(message.ToolCalls()) > 0
	if resuming && message.Role == kit.RoleModel && !hasToolCalls {
		return nil, false, errors.New("final response was saved but agent completion was not confirmed")
	}

	if message.Role == kit.RoleTool || hasToolCalls {
		history := NewHistory(params.SessionID, latest.ExecutionID, params.Entries, params.Events)
		if err := repairToolResults(ctx, history); err != nil {
			return nil, false, err
		}
	}

	if resuming {
		return nil, false, nil
	}

	return []kit.Message{input}, false, nil
}

func recoverFinish(ctx context.Context, params execution.ExecuteParams) (bool, error) {
	latest, found, err := params.Entries.Latest(ctx, params.SessionID, FinishEntryType)
	if err != nil {
		return false, fmt.Errorf("read agent finish: %w", err)
	}

	if !found || latest.ExecutionID != params.ExecutionID {
		return false, nil
	}

	var reason kit.FinishReason
	if err := json.Unmarshal(latest.Payload, &reason); err != nil {
		return false, fmt.Errorf("decode agent finish: %w", err)
	}

	return true, finishError(reason)
}

func repairToolResults(ctx context.Context, history *History) error {
	messages, err := history.Messages(ctx)
	if err != nil {
		return fmt.Errorf("read history: %w", err)
	}

	for _, call := range unresolvedToolCalls(messages) {
		result := kit.NewToolResult(call, kit.ToolOutput{}, errUnrecordedToolResult)
		message := kit.NewToolMessage(kit.NewToolResultContent(result))

		if err := history.Append(ctx, message); err != nil {
			return fmt.Errorf("record result for tool call %s: %w", call.ID, err)
		}
	}

	return nil
}

func unresolvedToolCalls(messages []kit.Message) []kit.ToolCall {
	results := make(map[string]struct{})
	index := len(messages) - 1

	for index >= 0 && messages[index].Role == kit.RoleTool {
		for _, result := range messages[index].ToolResults() {
			results[result.Call.ID] = struct{}{}
		}

		index--
	}

	if index < 0 || messages[index].Role != kit.RoleModel {
		return nil
	}

	calls := messages[index].ToolCalls()

	unresolved := make([]kit.ToolCall, 0, len(calls))
	for _, call := range calls {
		if _, ok := results[call.ID]; !ok {
			unresolved = append(unresolved, call)
		}
	}

	return unresolved
}
