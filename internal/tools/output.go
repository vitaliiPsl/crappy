package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	adkagent "github.com/vitaliiPsl/crappy-adk/agent"
	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
)

const (
	outputHeadPercent  = 60
	outputMarkerFormat = "[tool output exceeded the size limit and was truncated; %d lines (%d bytes) omitted]\n" +
		"[full output: %s; use read_file with start/end to inspect]"
)

type OutputCap struct {
	limit   int
	putBlob func(context.Context, string, []byte) (string, error)
}

func NewOutputCap(limit int, putBlob func(context.Context, string, []byte) (string, error)) *OutputCap {
	return &OutputCap{limit: limit, putBlob: putBlob}
}

func (c *OutputCap) Contribute(_ context.Context, build agent.BuildContext) (agent.Contribution, error) {
	return agent.Contribution{
		Options: []adkagent.Option{adkagent.WithOnToolResult(c.OnToolResult(build.SessionID))},
	}, nil
}

func (c *OutputCap) OnToolResult(sessionID string) kit.OnToolResult {
	return func(run *kit.RunContext, result kit.ToolResult) (kit.ToolResult, error) {
		if run.Err() != nil {
			return result, nil
		}

		contents := result.Output.Content
		changed := false

		for index, content := range contents {
			if content.Type != kit.ContentTypeText || content.Text == nil || len(content.Text.Text) <= c.limit {
				continue
			}

			capped, err := c.cap(run.Context, sessionID, content.Text.Text)
			if err != nil {
				return kit.ToolResult{}, fmt.Errorf("cap tool output: %w", err)
			}

			if !changed {
				result.Output.Content = slices.Clone(contents)
				changed = true
			}

			result.Output.Content[index] = kit.NewTextContent(capped)
		}

		if len(result.Error) > c.limit {
			capped, err := c.cap(run.Context, sessionID, result.Error)
			if err != nil {
				return kit.ToolResult{}, fmt.Errorf("cap tool error: %w", err)
			}

			result.Error = capped
		}

		return result, nil
	}
}

func (c *OutputCap) cap(ctx context.Context, sessionID, value string) (string, error) {
	path, err := c.putBlob(ctx, sessionID, []byte(value))
	if err != nil {
		return "", fmt.Errorf("store full output: %w", err)
	}

	return cappedPreview(value, path, c.limit)
}

func cappedPreview(value, path string, limit int) (string, error) {
	value = strings.ToValidUTF8(value, string(utf8.RuneError))
	marker := omissionMarker(value, path)

	available := limit - len(marker) - 2
	if available <= 0 {
		return "", errors.New("output limit is too small to include the full output path")
	}

	headLimit := available * outputHeadPercent / 100
	tailLimit := available - headLimit
	headEnd := utf8PrefixBoundary(value, headLimit)
	tailStart := utf8SuffixBoundary(value, tailLimit)
	marker = omissionMarker(value[headEnd:tailStart], path)

	return value[:headEnd] + "\n" + marker + "\n" + value[tailStart:], nil
}

func utf8PrefixBoundary(value string, limit int) int {
	boundary := min(limit, len(value))
	for boundary > 0 && boundary < len(value) && !utf8.RuneStart(value[boundary]) {
		boundary--
	}

	return boundary
}

func utf8SuffixBoundary(value string, limit int) int {
	boundary := max(len(value)-limit, 0)
	for boundary < len(value) && !utf8.RuneStart(value[boundary]) {
		boundary++
	}

	return boundary
}

func omissionMarker(value, path string) string {
	return fmt.Sprintf(outputMarkerFormat, lineCount(value), len(value), path)
}

func lineCount(value string) int {
	if value == "" {
		return 0
	}

	lines := strings.Count(value, "\n")
	if !strings.HasSuffix(value, "\n") {
		lines++
	}

	return lines
}
