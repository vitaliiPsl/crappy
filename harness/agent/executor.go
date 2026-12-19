package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	adkagent "github.com/vitaliiPsl/crappy-adk/agent"
	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
)

const (
	ExecutorName = "agent"
	EventType    = "agent.event"
)

var (
	errUnrecordedToolResult = errors.New("tool result was not recorded before execution ended; the tool may have changed external state, so verify it before retrying")

	_ execution.Executor = (*Executor)(nil)
)

type Executor struct {
	factory *Factory
}

func NewExecutor(factory *Factory) *Executor {
	return &Executor{factory: factory}
}

func (e *Executor) Execute(ctx context.Context, params execution.ExecuteParams) error {
	input, completed, err := recoverExecution(ctx, params)
	if err != nil || completed {
		return err
	}

	history := NewHistory(params.SessionID, params.ExecutionID, params.Entries, params.Events)
	request := BuildRequest{
		SessionID:    params.SessionID,
		ExecutionID:  params.ExecutionID,
		State:        params.State,
		History:      history,
		Interactions: params.Interactions,
	}

	var options []adkagent.Option
	if params.Steer != nil {
		options = append(options, adkagent.WithOnTurnStart(
			applySteering(params.Steer, history),
			),
		)
	}

	built, err := e.factory.Build(ctx, request, options...)
	if err != nil {
		return fmt.Errorf("build agent: %w", err)
	}

	stream := built.Stream(ctx, input...)
	if err := consumeStream(ctx, params.Events, params.ExecutionID, stream); err != nil {
		repairErr := repairToolResults(context.WithoutCancel(ctx), history)

		return errors.Join(err, repairErr)
	}

	return nil
}

func applySteering(steer execution.SteerFunc, history *History) kit.OnTurnStart {
	return func(run *kit.RunContext) error {
		return steer(run.Context, func(payload json.RawMessage) error {
			var message kit.Message
			if err := json.Unmarshal(payload, &message); err != nil {
				return fmt.Errorf("decode steering input: %w", err)
			}

			return history.Append(run.Context, message)
		})
	}
}

func consumeStream(
	ctx context.Context,
	events event.Publisher,
	executionID string,
	stream *kit.Stream[kit.AgentEvent, kit.AgentResponse],
) error {
	for value := range stream.Iter() {
		if err := events.Emit(ctx, executionID, EventType, value); err != nil {
			return err
		}
	}

	_, err := stream.Result()

	return err
}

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

	var message kit.Message
	if err := json.Unmarshal(latest.Payload, &message); err != nil {
		return nil, false, fmt.Errorf("decode latest message: %w", err)
	}

	hasToolCalls := message.Role == kit.RoleModel && len(message.ToolCalls()) > 0
	if message.Role == kit.RoleTool || hasToolCalls {
		history := NewHistory(params.SessionID, latest.ExecutionID, params.Entries, params.Events)
		if err := repairToolResults(ctx, history); err != nil {
			return nil, false, err
		}
	}

	if latest.ExecutionID != params.ExecutionID {
		return []kit.Message{input}, false, nil
	}

	completed := message.Role == kit.RoleModel && !hasToolCalls

	return nil, completed, nil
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
