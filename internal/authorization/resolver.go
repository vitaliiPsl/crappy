package authorization

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/interaction"
)

type Evidence struct {
	EntryID     uint64                `json:"entry_id"`
	ExecutionID string                `json:"execution_id"`
	Message     *kit.Message          `json:"message,omitempty"`
	Question    *interaction.Question `json:"question,omitempty"`
	Answer      *interaction.Answer   `json:"answer,omitempty"`
}

type Resolver struct {
	entries entry.Store
}

func NewResolver(entries entry.Store) *Resolver {
	return &Resolver{entries: entries}
}

func (r *Resolver) Resolve(ctx context.Context, sessionID, executionID string) ([]Evidence, error) {
	entries, err := r.entries.List(ctx, sessionID, 0)
	if err != nil {
		return nil, err
	}

	// ADK commits the initial input before steering. Only that input links executions.
	first := make(map[string]int)
	for i, record := range slices.Backward(entries) {
		if record.Type == agent.MessageEntryType {
			first[record.ExecutionID] = i
		}
	}

	var chain [][]Evidence

	end := len(entries)
	for {
		start, found := first[executionID]
		if !found || start >= end {
			return nil, fmt.Errorf("missing or out-of-order input for execution %q", executionID)
		}

		evidence, source, err := executionEvidence(entries[start:end])
		if err != nil {
			return nil, fmt.Errorf("execution %q: %w", executionID, err)
		}

		chain = append(chain, evidence)

		if source == "" {
			break
		}

		executionID, end = source, start
	}

	slices.Reverse(chain)

	return slices.Concat(chain...), nil
}

func executionEvidence(entries []entry.Entry) ([]Evidence, string, error) {
	first := entries[0]

	var input kit.Message
	if err := json.Unmarshal(first.Payload, &input); err != nil {
		return nil, "", fmt.Errorf("decode input %d: %w", first.ID, err)
	}

	if input.Role != kit.RoleUser {
		return nil, "", fmt.Errorf("missing initial input at entry %d", first.ID)
	}

	source, err := sourceExecution(input.Metadata)
	if err != nil {
		return nil, "", err
	}

	evidence := []Evidence{{EntryID: first.ID, ExecutionID: first.ExecutionID, Message: &input}}
	pending := make(map[string]interaction.Question)

	for _, record := range entries[1:] {
		if record.ExecutionID != first.ExecutionID {
			continue
		}

		item := Evidence{EntryID: record.ID, ExecutionID: record.ExecutionID}

		switch record.Type {
		case agent.MessageEntryType:
			var message kit.Message
			if err := json.Unmarshal(record.Payload, &message); err != nil {
				return nil, "", fmt.Errorf("decode message %d: %w", record.ID, err)
			}

			if message.Role != kit.RoleUser || message.Metadata["origin"] == "background" {
				continue
			}

			if message.Metadata["origin"] != "user" {
				return nil, "", fmt.Errorf("unknown steering origin at entry %d", record.ID)
			}

			item.Message = &message
			evidence = append(evidence, item)

		case interaction.RequestedEntryType:
			var request interaction.Request
			if err := json.Unmarshal(record.Payload, &request); err != nil {
				return nil, "", fmt.Errorf("decode question %d: %w", record.ID, err)
			}

			pending[request.ID] = request.Question

		case interaction.CancelledEntryType:
			var id string
			if err := json.Unmarshal(record.Payload, &id); err != nil {
				return nil, "", fmt.Errorf("decode cancellation %d: %w", record.ID, err)
			}

			delete(pending, id)

		case interaction.AnsweredEntryType:
			var response interaction.Response
			if err := json.Unmarshal(record.Payload, &response); err != nil {
				return nil, "", fmt.Errorf("decode answer %d: %w", record.ID, err)
			}

			question, found := pending[response.RequestID]
			if !found {
				return nil, "", fmt.Errorf("unmatched answer at entry %d", record.ID)
			}

			delete(pending, response.RequestID)

			item.Question = &question
			item.Answer = &response.Answer
			evidence = append(evidence, item)
		}
	}

	return evidence, source, nil
}

func sourceExecution(metadata map[string]string) (string, error) {
	origin := metadata["origin"]
	creator := metadata["created_by"]
	source := metadata["source_execution_id"]

	switch {
	case origin == "user", origin == "schedule" && creator == "user":
		if source == "" {
			return "", nil
		}
	case origin == "background", origin == "schedule" && creator == "agent":
		if source != "" {
			return source, nil
		}
	}

	return "", fmt.Errorf("unknown or inconsistent input origin %q", origin)
}
