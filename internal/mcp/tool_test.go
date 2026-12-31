package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

func TestToolPreservesRichAndStructuredErrorOutput(t *testing.T) {
	t.Parallel()

	result := &mcpsdk.CallToolResult{
		IsError: true, StructuredContent: map[string]any{"retryable": false},
		Content: []mcpsdk.Content{
			&mcpsdk.TextContent{Text: "The requested record is unavailable."},
			&mcpsdk.ImageContent{MIMEType: "image/png", Data: []byte("image")},
			&mcpsdk.AudioContent{MIMEType: "audio/wav", Data: []byte("audio")},
			&mcpsdk.ResourceLink{URI: "test://record", Name: "record", Title: "Record"},
			&mcpsdk.EmbeddedResource{Resource: &mcpsdk.ResourceContents{URI: "test://context", Text: "context"}},
		},
	}
	server := newTestServer()
	definition := &mcpsdk.Tool{Name: "details", Description: "Read details", InputSchema: map[string]any{"type": "object"}}
	server.AddTool(definition, func(context.Context, *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		return result, nil
	})
	connections := connected(t, ServerConfig{Name: "records", Tools: []string{"details"}, URL: serveHTTP(t, server).URL})

	remote := connections.Servers()[0].Tools[0]

	output, err := remote.Execute(kit.NewRunContext(t.Context()), kit.NewToolCall("call", remote.Definition().Name, nil))
	if err == nil || !strings.Contains(err.Error(), "record is unavailable") || len(output.Content) != 5 || output.Structured == nil {
		t.Fatalf("remote error lost its output: %+v, %v", output, err)
	}

	if string(output.Content[1].Image.Data) != "image" || string(output.Content[2].Audio.Data) != "audio" ||
		output.Content[3].Resource.URI != "test://record" || output.Content[4].Resource.Text != "context" {
		t.Fatalf("rich content changed: %+v", output.Content)
	}
}

func TestToolRespectsCallerCancellation(t *testing.T) {
	t.Parallel()

	connections := connected(t, ServerConfig{Name: "test", Tools: []string{"slow"}, URL: serveHTTP(t, newTestServer()).URL})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	remote := connections.Servers()[0].Tools[0]

	_, err := remote.Execute(kit.NewRunContext(ctx), kit.NewToolCall("call", remote.Definition().Name, nil))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled call = %v", err)
	}
}
