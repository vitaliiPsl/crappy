package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/x/tool"

	"github.com/vitaliipsl/crappy/harness/agent"
)

const timeoutArgument = "timeout_seconds"

type Timeout struct {
	config Config
	except []string
}

func NewTimeout(config Config, except ...string) *Timeout {
	return &Timeout{config: config, except: except}
}

func (t *Timeout) Contribute(_ context.Context, build agent.BuildContext) (agent.Contribution, error) {
	return agent.Contribution{ToolSet: &timedTools{ToolSet: build.ToolSet, timeout: t}}, nil
}

func (t *Timeout) Wrap(underlying kit.Tool) (kit.Tool, error) {
	if slices.Contains(t.except, underlying.Definition().Name) {
		return underlying, nil
	}

	arguments := []tool.Argument{{Name: timeoutArgument, Schema: t.schema()}}

	return tool.Wrap(underlying, arguments, t.execute)
}

func (t *Timeout) execute(run *kit.RunContext, call kit.ToolCall, next tool.Next) (kit.ToolOutput, error) {
	timeout, err := t.duration(call.Arguments)
	if err != nil {
		return kit.ToolOutput{}, err
	}

	ctx, cancel := context.WithTimeout(run.Context, timeout)
	defer cancel()

	child := *run
	child.Context = ctx

	output, err := next(&child, call)

	if parentErr := run.Err(); parentErr != nil {
		return kit.ToolOutput{}, parentErr
	}

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return kit.ToolOutput{}, fmt.Errorf("tool execution timed out after %s", timeout)
	}

	return output, err
}

func (t *Timeout) duration(arguments map[string]any) (time.Duration, error) {
	value, exists := arguments[timeoutArgument]
	if !exists {
		return t.config.Timeout, nil
	}

	data, err := json.Marshal(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", timeoutArgument, err)
	}

	var seconds int64
	if err := json.Unmarshal(data, &seconds); err != nil || seconds <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", timeoutArgument)
	}

	maxSeconds := int64(t.config.MaxTimeout / time.Second)
	if seconds > maxSeconds {
		return 0, fmt.Errorf("%s exceeds the maximum of %d seconds", timeoutArgument, maxSeconds)
	}

	return time.Duration(seconds) * time.Second, nil
}

func (t *Timeout) schema() map[string]any {
	return map[string]any{
		"type":        "integer",
		"minimum":     int64(1),
		"maximum":     int64(t.config.MaxTimeout / time.Second),
		"description": fmt.Sprintf("Execution timeout in seconds (default %d)", int64(t.config.Timeout/time.Second)),
	}
}
