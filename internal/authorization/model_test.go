package authorization_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"

	"github.com/vitaliipsl/crappy/internal/authorization"
	"github.com/vitaliipsl/crappy/internal/input"
)

type reviewModel struct {
	model kit.Model
}

func (r reviewModel) Resolve(context.Context) (kit.Model, error) {
	return r.model, nil
}

func TestModelReviewerRequestsOneDecision(t *testing.T) {
	t.Parallel()

	model := kittest.NewModel(t, kittest.ModelResult{Response: kit.ModelResponse{
		Message:      kit.NewModelMessage(kit.NewTextContent(`{"decision":"ask"}`)),
		FinishReason: kit.FinishReasonStop,
	}})

	reviewer := authorization.NewModelReviewer(reviewModel{model})
	if _, err := reviewer.Review(t.Context(), reviewRequest(t)); err != nil {
		t.Fatal(err)
	}

	output := model.CallAt(0).OutputSchema
	if output == nil || output.Name != "authorization" {
		t.Fatalf("review schema = %+v", output)
	}

	schema := output.Schema
	if !reflect.DeepEqual(schema["required"], []any{"decision"}) || schema["additionalProperties"] != false {
		t.Fatalf("expected exactly one required decision: %v", schema)
	}

	properties := schema["properties"].(map[string]any)
	field := properties["decision"].(map[string]any)

	if field["type"] != "string" || !reflect.DeepEqual(field["enum"], []authorization.Decision{"allow", "deny", "ask"}) {
		t.Fatalf("decision schema = %v", field)
	}
}

func TestModelReviewerRequiresOneCompleteDecision(t *testing.T) {
	t.Parallel()

	request := reviewRequest(t)

	for _, test := range []struct {
		name   string
		text   string
		reason kit.FinishReason
		err    error
		want   authorization.Decision
	}{
		{name: "allow", text: `{ "decision": "allow" }`, want: authorization.Allow},
		{name: "escaped value", text: `{"decision":"\u0061llow"}`, want: authorization.Allow},
		{name: "deny", text: `{"decision":"deny"}`, want: authorization.Deny},
		{name: "ask", text: `{"decision":"ask"}`, want: authorization.Ask},
		{name: "truncated", text: `{"decision":"allow"}`, reason: kit.FinishReasonMaxTokens},
		{name: "tool call", text: `{"decision":"allow"}`, reason: kit.FinishReasonToolCall},
		{name: "model failure", text: `{"decision":"allow"}`, err: errors.New("offline")},
		{name: "no response"},
		{name: "plain text", text: "allow"},
		{name: "unknown", text: `{"decision":"review"}`},
		{name: "missing", text: `{}`},
		{name: "wrong type", text: `{"decision":true}`},
		{name: "extra field", text: `{"decision":"allow","scope":"always"}`},
		{name: "wrong case", text: `{"Decision":"allow"}`},
		{name: "conflicting", text: `{"decision":"deny","decision":"allow"}`},
		{name: "escaped duplicate", text: `{"decision":"deny","\u0064ecision":"allow"}`},
		{name: "trailing data", text: `{"decision":"allow"} {}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.reason == "" {
				test.reason = kit.FinishReasonStop
			}

			model := kittest.NewModel(t, kittest.ModelResult{
				Response: kit.ModelResponse{
					Message:      kit.NewModelMessage(kit.NewTextContent(test.text)),
					FinishReason: test.reason,
				},
				Error: test.err,
			})

			got, err := authorization.NewModelReviewer(reviewModel{model}).Review(t.Context(), request)
			if test.want == "" {
				if err == nil || got != authorization.Ask {
					t.Fatalf("invalid review = %q, %v", got, err)
				}

				return
			}

			if got != test.want || err != nil {
				t.Fatalf("decision = %q, %v, want %q", got, err, test.want)
			}
		})
	}
}

func TestModelReviewerSkipsMissingOrUnsupportedEvidence(t *testing.T) {
	t.Parallel()

	model := kittest.NewModel(t)
	reviewer := authorization.NewModelReviewer(reviewModel{model})
	request := authorization.ReviewRequest{Tool: "bash", Workdir: t.TempDir()}

	if decision, err := reviewer.Review(t.Context(), request); decision != authorization.Ask || err != nil {
		t.Fatalf("missing evidence = %q, %v", decision, err)
	}

	image := kit.NewUserMessage(kit.NewImageContent("image/png", []byte("image")))
	request.Evidence = []authorization.Evidence{{Message: &image}}

	if decision, err := reviewer.Review(t.Context(), request); decision != authorization.Ask || err != nil {
		t.Fatalf("unsupported evidence = %q, %v", decision, err)
	}

	model.AssertNeverCalled(t)
}

func reviewRequest(t *testing.T) authorization.ReviewRequest {
	t.Helper()

	task := input.User(kit.NewTextContent("Check the branch.")).Input.(kit.Message)

	return authorization.ReviewRequest{
		Tool:      "bash",
		Arguments: map[string]any{"command": "git status"},
		Workdir:   t.TempDir(),
		Evidence:  []authorization.Evidence{{Message: &task}},
	}
}
