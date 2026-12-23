package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/client"
	"github.com/vitaliipsl/crappy/internal/service"
)

const prompt = "> "

type Sessions interface {
	Create(context.Context, service.CreateSessionRequest) (state.Record, error)
	Execute(context.Context, string, ...kit.Content) (string, error)
	Subscribe(context.Context, string, uint64) (event.Subscription, error)
}

type Client struct {
	sessions  Sessions
	sessionID string
	input     io.Reader
	output    io.Writer
}

type input struct {
	text string
	err  error
}

func New(
	sessions Sessions,
	sessionID string,
	input io.Reader,
	output io.Writer,
) *Client {
	return &Client{
		sessions:  sessions,
		sessionID: sessionID,
		input:     input,
		output:    output,
	}
}

func (c *Client) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	inputs := c.readInput(ctx)
	sessionID := c.sessionID

	var text string
	if sessionID == "" {
		first, err := c.nextMessage(ctx, inputs, nil)
		if err != nil || first == "" {
			return err
		}

		request := service.CreateSessionRequest{
			Metadata: map[string]string{client.SessionTitleKey: client.SessionTitle(first)},
		}

		opened, err := c.sessions.Create(ctx, request)
		if err != nil {
			return fmt.Errorf("create session: %w", err)
		}

		sessionID, text = opened.ID, first
	}

	subscription, err := c.sessions.Subscribe(ctx, sessionID, 0)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	defer subscription.Close()

	for {
		if text != "" {
			id, err := c.sessions.Execute(ctx, sessionID, kit.NewTextContent(text))
			if err != nil {
				return fmt.Errorf("execute: %w", err)
			}

			if err := c.writeResponse(ctx, subscription, id); err != nil {
				return err
			}
		}

		text, err = c.nextMessage(ctx, inputs, subscription.Events())
		if err != nil {
			return err
		}

		if text == "" {
			return subscription.Err()
		}
	}
}

func (c *Client) nextMessage(ctx context.Context, inputs <-chan input, events <-chan event.Event) (string, error) {
	prompted := false
	for {
		if !prompted {
			if _, err := io.WriteString(c.output, prompt); err != nil {
				return "", fmt.Errorf("write prompt: %w", err)
			}

			prompted = true
		}

		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case _, ok := <-events:
			if !ok {
				return "", ctx.Err()
			}
		case value, ok := <-inputs:
			if !ok {
				return "", nil
			}

			if value.err != nil {
				return "", fmt.Errorf("read input: %w", value.err)
			}

			if text := strings.TrimSpace(value.text); text != "" {
				return text, nil
			}

			prompted = false
		}
	}
}

func (c *Client) writeResponse(ctx context.Context, subscription event.Subscription, id string) error {
	var streamed string
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case value, ok := <-subscription.Events():
			if !ok {
				if err := subscription.Err(); err != nil {
					return fmt.Errorf("subscription: %w", err)
				}

				return ctx.Err()
			}

			if value.ExecutionID != id {
				continue
			}

			switch value.Type {
			case agent.EventType:
				text, err := c.writeDelta(value)
				if err != nil {
					return err
				}

				streamed += text
			case agent.MessageEntryType:
				if err := c.writeUnstreamed(value, streamed); err != nil {
					return err
				}

				streamed = ""
			case execution.EntryType:
				var record execution.Record
				if err := json.Unmarshal(value.Payload, &record); err != nil {
					return fmt.Errorf("decode execution: %w", err)
				}

				if !record.Status.Terminal() && record.Status != execution.Interrupted {
					continue
				}

				return c.finish(record)
			}
		}
	}
}

func (c *Client) writeDelta(value event.Event) (string, error) {
	var agentEvent kit.AgentEvent
	if err := json.Unmarshal(value.Payload, &agentEvent); err != nil {
		return "", fmt.Errorf("decode agent event: %w", err)
	}

	if agentEvent.Type != kit.EventContentDelta ||
		agentEvent.Content == nil ||
		agentEvent.Content.Text == nil {
		return "", nil
	}

	text := agentEvent.Content.Text.Text
	if _, err := io.WriteString(c.output, text); err != nil {
		return "", fmt.Errorf("write content delta: %w", err)
	}

	return text, nil
}

func (c *Client) writeUnstreamed(value event.Event, streamed string) error {
	var message kit.Message
	if err := json.Unmarshal(value.Payload, &message); err != nil {
		return fmt.Errorf("decode agent message: %w", err)
	}

	if message.Role != kit.RoleModel {
		return nil
	}

	var text strings.Builder
	for _, content := range message.Content {
		if content.Text != nil {
			text.WriteString(content.Text.Text)
		}
	}

	if completed := text.String(); strings.HasPrefix(completed, streamed) {
		if _, err := io.WriteString(c.output, completed[len(streamed):]); err != nil {
			return fmt.Errorf("write agent message: %w", err)
		}
	}

	return nil
}

func (c *Client) finish(record execution.Record) error {
	if _, err := fmt.Fprintln(c.output); err != nil {
		return fmt.Errorf("finish response: %w", err)
	}

	if record.Status == execution.Failed {
		if _, err := fmt.Fprintf(c.output, "error: %s\n", record.Error); err != nil {
			return fmt.Errorf("write execution error: %w", err)
		}
	}

	return nil
}

func (c *Client) readInput(ctx context.Context) <-chan input {
	inputs := make(chan input)
	scanner := bufio.NewScanner(c.input)

	go func() {
		defer close(inputs)

		for scanner.Scan() {
			if !sendInput(ctx, inputs, input{text: scanner.Text()}) {
				return
			}
		}

		if err := scanner.Err(); err != nil {
			sendInput(ctx, inputs, input{err: err})
		}
	}()

	return inputs
}

func sendInput(ctx context.Context, inputs chan<- input, value input) bool {
	select {
	case inputs <- value:
		return true
	case <-ctx.Done():
		return false
	}
}
