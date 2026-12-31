package tools_test

import (
	"strings"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kittest"
	"github.com/vitaliiPsl/crappy-adk/x/toolset"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/internal/tools"
)

func TestTimedToolsRejectEntireBatchOnSchemaConflict(t *testing.T) {
	t.Parallel()

	timeout := tools.NewTimeout(tools.DefaultConfig())

	contribution, err := timeout.Contribute(t.Context(), agent.BuildContext{ToolSet: toolset.New()})
	if err != nil {
		t.Fatal(err)
	}

	first := kittest.NewTool(t, "first", "")

	alreadyTimed, err := timeout.Wrap(kittest.NewTool(t, "second", ""))
	if err != nil {
		t.Fatal(err)
	}

	set := contribution.ToolSet
	if err := set.Register(first, alreadyTimed); err == nil || !strings.Contains(err.Error(), "timeout_seconds") {
		t.Fatalf("schema conflict = %v", err)
	}

	if len(set.Tools()) != 0 {
		t.Fatal("partially registered tools")
	}
}
