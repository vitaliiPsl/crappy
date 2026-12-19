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
	ExecutorName    = "agent"
	EventType       = "agent.event"
	FinishEntryType = "agent.finish"
)

var _ execution.Executor = (*Executor)(nil)

type Executor struct {
	factory *Factory
}

func NewExecutor(factory *Factory) *Executor {
	return &Executor{factory: factory}
}

func (e *Executor) Execute(ctx context.Context, params execution.ExecuteParams) error {
	input, finished, err := recoverExecution(ctx, params)
	if err != nil || finished {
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
		options = append(options, adkagent.WithOnTurnStart(applySteering(params.Steer, history)))
	}

	agent, err := e.factory.Build(ctx, request, options...)
	if err != nil {
		return fmt.Errorf("build agent: %w", err)
	}

	stream := agent.Stream(ctx, input...)
	response, err := consumeStream(ctx, params.Events, params.ExecutionID, stream)

	return finishRun(context.WithoutCancel(ctx), params, history, response, err)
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
) (kit.AgentResponse, error) {
	for value := range stream.Iter() {
		if err := events.Emit(ctx, executionID, EventType, value); err != nil {
			return kit.AgentResponse{}, err
		}
	}

	return stream.Result()
}

func finishRun(
	ctx context.Context,
	params execution.ExecuteParams,
	history *History,
	response kit.AgentResponse,
	runErr error,
) error {
	reason := response.FinishReason
	if runErr != nil {
		repairErr := repairToolResults(ctx, history)
		runErr = errors.Join(runErr, repairErr)

		switch reason {
		case "", kit.FinishReasonStop, kit.FinishReasonToolCall:
			return runErr
		}
	}

	if reason == "" {
		reason = kit.FinishReasonUnknown
	}

	result := errors.Join(finishError(reason), runErr)
	if err := params.Events.Commit(ctx, params.ExecutionID, FinishEntryType, reason); err != nil {
		return errors.Join(result, fmt.Errorf("record agent finish: %w", err))
	}

	return result
}

func finishError(reason kit.FinishReason) error {
	switch reason {
	case kit.FinishReasonStop:
		return nil
	case kit.FinishReasonMaxTokens:
		return errors.New("response truncated at the model's output token limit")
	case kit.FinishReasonSafety:
		return errors.New("response blocked by the model's safety filter")
	case kit.FinishReasonToolCall:
		return errors.New("agent stopped with a pending tool call")
	case "", kit.FinishReasonUnknown:
		return errors.New("response incomplete because the model's finish reason is unknown")
	default:
		return fmt.Errorf("response incomplete because the model returned an unrecognized finish reason %q", reason)
	}
}
