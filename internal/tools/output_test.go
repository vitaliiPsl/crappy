package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
	"github.com/vitaliipsl/crappy/internal/tools/filesystem"
)

const testOutputLimit = 1024

func TestOutputCapStoresFullTextForReadFile(t *testing.T) {
	t.Parallel()

	hook, root := newTestOutputCap(t)
	value := numberedLines(400)

	result, err := hook(kit.NewRunContext(t.Context()), kit.ToolResult{Output: kit.NewToolOutput(kit.NewTextContent(value))})
	if err != nil {
		t.Fatal(err)
	}

	preview := result.Output.Content[0].Text.Text
	if len(preview) > testOutputLimit || !strings.HasPrefix(preview, "line 000\n") || !strings.HasSuffix(preview, "line 399") {
		t.Fatalf("preview does not preserve bounded head and tail: %q", preview)
	}

	path := assertFullOutputBlob(t, root, preview, value)
	if !strings.Contains(preview, "use read_file with start/end to inspect") {
		t.Fatalf("preview has no retrieval instructions: %q", preview)
	}

	read := filesystem.NewReadFile(t.TempDir())

	selected, err := read.Execute(kit.NewRunContext(t.Context()), kit.NewToolCall("read", "read_file", map[string]any{
		"path": path, "start": 201, "end": 201,
	}))
	if err != nil || selected.Content[0].Text.Text != "line 200" {
		t.Fatalf("read omitted output = %+v, error = %v", selected, err)
	}
}

func TestOutputCapPreservesRichContentAndOriginalOutput(t *testing.T) {
	t.Parallel()

	hook, _ := newTestOutputCap(t)
	first := numberedLines(400)
	second := strings.Repeat("second output\n", 200)
	image := kit.NewImageContent("image/png", []byte("image"))
	input := kit.NewToolOutput(kit.NewTextContent(first), image, kit.NewTextContent(second))
	input.Structured = map[string]any{"status": "done"}

	result, err := hook(kit.NewRunContext(t.Context()), kit.ToolResult{Output: input})
	if err != nil {
		t.Fatal(err)
	}

	output := result.Output
	if len(output.Content) != 3 || !reflect.DeepEqual(output.Content[1], image) || !reflect.DeepEqual(output.Structured, input.Structured) {
		t.Fatalf("rich output changed: %+v", output)
	}

	for _, index := range []int{0, 2} {
		preview := output.Content[index].Text.Text
		if len(preview) > testOutputLimit || !strings.Contains(preview, "full output:") {
			t.Fatalf("content %d was not capped: %q", index, preview)
		}
	}

	if input.Content[0].Text.Text != first || input.Content[2].Text.Text != second {
		t.Fatal("capping mutated the original output")
	}
}

func TestOutputCapStoresFullError(t *testing.T) {
	t.Parallel()

	hook, root := newTestOutputCap(t)
	call := kit.NewToolCall("call", "test", nil)
	original := kit.NewToolResult(call, kit.ToolOutput{}, errors.New(numberedLines(400)))

	result, err := hook(kit.NewRunContext(t.Context()), original)
	if err != nil || len(result.Error) > testOutputLimit || !reflect.DeepEqual(result.Call, call) {
		t.Fatalf("capped error = %+v, %v", result, err)
	}

	assertFullOutputBlob(t, root, result.Error, original.Error)
}

func TestOutputCapLeavesSmallAndNonTextResultsUnchanged(t *testing.T) {
	t.Parallel()

	capper := NewOutputCap(testOutputLimit, func(context.Context, string, []byte) (string, error) {
		t.Fatal("small or non-text output was stored")

		return "", nil
	})
	hook := capper.OnToolResult("session")

	for _, output := range []kit.ToolOutput{
		kit.NewToolOutput(kit.NewTextContent("small")),
		kit.NewToolOutput(kit.NewImageContent("image/png", make([]byte, 2048))),
		kit.NewStructuredToolOutput(map[string]any{"large": strings.Repeat("x", 2048)}),
	} {
		original := kit.ToolResult{Output: output, Error: "small error"}

		got, err := hook(kit.NewRunContext(t.Context()), original)
		if err != nil || !reflect.DeepEqual(got, original) {
			t.Fatalf("small result changed: %+v, %v", got, err)
		}
	}
}

func TestOutputCapReportsStorageFailuresWithoutExposingFullOutput(t *testing.T) {
	t.Parallel()

	storageErr := errors.New("storage unavailable")
	capper := NewOutputCap(testOutputLimit, func(context.Context, string, []byte) (string, error) {
		return "", storageErr
	})
	hook := capper.OnToolResult("session")

	for _, output := range []kit.ToolOutput{{}, kit.NewToolOutput(kit.NewTextContent(numberedLines(400)))} {
		result, err := hook(kit.NewRunContext(t.Context()), kit.ToolResult{Output: output, Error: numberedLines(400)})
		if !errors.Is(err, storageErr) || len(err.Error()) > testOutputLimit || !reflect.DeepEqual(result, kit.ToolResult{}) {
			t.Fatalf("unexpected storage failure: %+v, %v", result, err)
		}
	}
}

func TestOutputCapPreservesCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	capper := NewOutputCap(testOutputLimit, func(context.Context, string, []byte) (string, error) {
		t.Fatal("cancelled output was stored")

		return "", nil
	})
	original := kit.ToolResult{Error: numberedLines(400)}

	result, err := capper.OnToolResult("session")(kit.NewRunContext(ctx), original)
	if err != nil || !reflect.DeepEqual(result, original) {
		t.Fatalf("cancelled result = %+v, %v", result, err)
	}
}

func TestOutputCapStoresOutsideToolTimeout(t *testing.T) {
	t.Parallel()

	var toolContext context.Context

	config := Config{Timeout: time.Minute, MaxTimeout: time.Minute, MaxOutputBytes: testOutputLimit}

	timed, err := NewTimeout(config).Wrap(testTool{
		definition: kit.ToolDefinition{Name: "test"},
		execute: func(run *kit.RunContext, _ kit.ToolCall) (kit.ToolOutput, error) {
			toolContext = run.Context

			return kit.NewToolOutput(kit.NewTextContent(numberedLines(400))), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	capper := NewOutputCap(config.MaxOutputBytes, func(ctx context.Context, _ string, _ []byte) (string, error) {
		if ctx.Err() != nil || !errors.Is(toolContext.Err(), context.Canceled) {
			t.Fatal("storage must use the parent context after the tool context closes")
		}

		return "/full-output", nil
	})

	run := kit.NewRunContext(t.Context())
	call := kit.NewToolCall("call", "test", nil)

	output, err := timed.Execute(run, call)
	if err != nil {
		t.Fatal(err)
	}

	result, err := capper.OnToolResult("session")(run, kit.NewToolResult(call, output, nil))
	if err != nil || !strings.Contains(result.Output.Content[0].Text.Text, "/full-output") {
		t.Fatalf("capped result = %+v, %v", result, err)
	}
}

func TestCappedPreviewPreservesUTF8AndLimit(t *testing.T) {
	t.Parallel()

	for _, value := range []string{strings.Repeat("🙂", 600), strings.Repeat("x\xff", 2000)} {
		preview, err := cappedPreview(value, "/full-output", testOutputLimit)
		if err != nil {
			t.Fatal(err)
		}

		if !utf8.ValidString(preview) || len(preview) > testOutputLimit {
			t.Fatalf("invalid or oversized preview: %q", preview)
		}
	}
}

func newTestOutputCap(t *testing.T) (kit.OnToolResult, string) {
	t.Helper()

	root := t.TempDir()

	storage, err := jsonl.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}

	if err := storage.SessionStore().Save(t.Context(), state.Record{ID: "session"}); err != nil {
		t.Fatal(err)
	}

	return NewOutputCap(testOutputLimit, storage.PutBlob).OnToolResult("session"), root
}

func assertFullOutputBlob(t *testing.T, root, preview, want string) string {
	t.Helper()

	paths, err := filepath.Glob(filepath.Join(root, "session", "blobs", "*"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("blob paths = %v, error = %v; want one full output", paths, err)
	}

	path := paths[0]
	if !strings.Contains(preview, path) {
		t.Fatalf("preview does not reference %q: %q", path, preview)
	}

	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("full output differs: error = %v", err)
	}

	return path
}

func numberedLines(count int) string {
	lines := make([]string, count)
	for index := range lines {
		lines[index] = fmt.Sprintf("line %03d", index)
	}

	return strings.Join(lines, "\n")
}
