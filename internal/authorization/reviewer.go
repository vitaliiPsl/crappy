package authorization

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	jsonv2 "github.com/go-json-experiment/json"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/x/output"

	"github.com/vitaliipsl/crappy/harness/agent"
)

const reviewTimeout = 30 * time.Second

//go:embed review.md
var reviewInstructions string

var reviewDecisions = []Decision{Allow, Deny, Ask}

var reviewSchema = func() kit.OutputSchema {
	schema := output.MustFor[reviewResult]("authorization", "Authorization decision for one tool call")
	properties := schema.Schema["properties"].(map[string]any)
	properties["decision"].(map[string]any)["enum"] = reviewDecisions

	return schema
}()

type reviewResult struct {
	Decision Decision `json:"decision" jsonschema:"Whether to allow the tool call, deny it, or ask the user"`
}

type ModelReviewer struct {
	models   agent.ModelResolver
	resolver *Resolver
}

func NewModelReviewer(models agent.ModelResolver, resolver *Resolver) *ModelReviewer {
	return &ModelReviewer{models: models, resolver: resolver}
}

func (r *ModelReviewer) Review(ctx context.Context, build agent.BuildRequest, call kit.ToolCall) (Decision, error) {
	request, err := r.resolver.Resolve(ctx, build, call)
	if err != nil {
		return Ask, fmt.Errorf("resolve review request: %w", err)
	}

	if request.Tool == "" || !hasTextEvidence(request.Evidence) {
		return Ask, nil
	}

	data, err := json.Marshal(request)
	if err != nil {
		return Ask, fmt.Errorf("encode review request: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()

	model, err := r.models.Resolve(ctx)
	if err != nil {
		return Ask, fmt.Errorf("resolve reviewer: %w", err)
	}

	response, err := model.Generate(ctx, kit.ModelRequest{
		Instructions: reviewInstructions,
		Messages:     []kit.Message{kit.NewUserMessage(kit.NewTextContent(string(data)))},
		OutputSchema: &reviewSchema,
	})
	if err != nil {
		return Ask, fmt.Errorf("review tool call: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return Ask, err
	}

	return reviewDecision(response)
}

func hasTextEvidence(evidence []Evidence) bool {
	if len(evidence) == 0 || evidence[0].Message == nil {
		return false
	}

	for _, item := range evidence {
		if item.Message == nil {
			continue
		}

		hasText := false
		for _, part := range item.Message.Content {
			if part.Type != kit.ContentTypeText || part.Text == nil {
				return false
			}

			hasText = hasText || strings.TrimSpace(part.Text.Text) != ""
		}

		if !hasText {
			return false
		}
	}

	return true
}

func reviewDecision(response kit.ModelResponse) (Decision, error) {
	if response.FinishReason != kit.FinishReasonStop {
		return Ask, fmt.Errorf("unexpected review finish reason %q", response.FinishReason)
	}

	message := response.Message
	if message.Role != kit.RoleModel || message.TextContent() == nil || len(message.ToolCalls()) != 0 {
		return Ask, errors.New("expected a text decision from the reviewer")
	}

	var result reviewResult

	data := []byte(kit.ContentsText(message.Content))
	if err := jsonv2.Unmarshal(data, &result, jsonv2.RejectUnknownMembers(true)); err != nil {
		return Ask, fmt.Errorf("decode review: %w", err)
	}

	if !slices.Contains(reviewDecisions, result.Decision) {
		return Ask, fmt.Errorf("invalid review decision %q", result.Decision)
	}

	return result.Decision, nil
}
