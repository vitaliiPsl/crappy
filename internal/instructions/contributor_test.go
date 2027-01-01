package instructions_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/instructions"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

func TestContributorRendersLocalInstructions(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	project := filepath.Join(root, "project")
	writeInstruction(t, root, "AGENTS.md", "First")
	writeInstruction(t, project, "CLAUDE.md", "Second")

	contributor := instructions.NewContributor(instructions.NewSource(t.TempDir()))

	contribution, err := contributor.Contribute(t.Context(), buildContext(t, project))
	if err != nil {
		t.Fatal(err)
	}

	if contribution.Source != "File instructions" || len(contribution.Instructions) != 1 {
		t.Fatalf("contribution = %+v", contribution)
	}

	text := contribution.Instructions[0]

	want := "### " + filepath.Join(root, "AGENTS.md") + "\n\nFirst\n\n### " + filepath.Join(project, "CLAUDE.md") + "\n\nSecond"
	if !strings.HasSuffix(text, want) || strings.Contains(text, "## User instructions") {
		t.Fatalf("local instructions = %q", text)
	}
}

func TestContributorRefreshesFilesAndWorkdirBetweenExecutions(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	directory := t.TempDir()
	writeInstruction(t, directory, "AGENTS.md", "first version")
	build := buildContext(t, directory)
	contributor := instructions.NewContributor(instructions.NewSource(t.TempDir()))

	first, err := contributor.Contribute(ctx, build)
	if err != nil {
		t.Fatal(err)
	}

	repeated, err := contributor.Contribute(ctx, build)
	if err != nil {
		t.Fatal(err)
	}

	if first.Instructions[0] != repeated.Instructions[0] {
		t.Fatal("unchanged files produced different instructions")
	}

	writeInstruction(t, directory, "AGENTS.md", "second version")

	updated, err := contributor.Contribute(ctx, build)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(updated.Instructions[0], "first version") || !strings.Contains(updated.Instructions[0], "second version") {
		t.Fatalf("instructions did not refresh: %q", updated.Instructions[0])
	}

	other := t.TempDir()
	writeInstruction(t, other, "CLAUDE.md", "other directory")

	if err := build.State.Set(ctx, workdir.StateKey, other); err != nil {
		t.Fatal(err)
	}

	moved, err := contributor.Contribute(ctx, build)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(moved.Instructions[0], "second version") || !strings.Contains(moved.Instructions[0], "other directory") {
		t.Fatalf("instructions used the previous workdir: %q", moved.Instructions[0])
	}

	if !strings.Contains(first.Instructions[0], "first version") {
		t.Fatal("a later build changed an earlier contribution")
	}
}

func TestContributorWithGlobalInstructionsOnly(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()
	writeInstruction(t, configDir, "AGENTS.md", "Keep replies brief.")
	source := instructions.NewSource(configDir)

	contribution, err := instructions.NewContributor(source).Contribute(t.Context(), buildContext(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}

	if len(contribution.Instructions) != 1 || !strings.Contains(contribution.Instructions[0], "Keep replies brief.") ||
		strings.Contains(contribution.Instructions[0], "## Local instructions") {
		t.Fatalf("unexpected global guidance: %+v", contribution)
	}
}

func TestContributorSkipsEmptyInstructions(t *testing.T) {
	t.Parallel()

	contributor := instructions.NewContributor(instructions.NewSource(t.TempDir()))

	contribution, err := contributor.Contribute(t.Context(), buildContext(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}

	if len(contribution.Instructions) != 0 {
		t.Fatalf("empty instructions produced a section: %+v", contribution)
	}
}

func buildContext(t *testing.T, directory string) agent.BuildContext {
	t.Helper()

	ctx := t.Context()

	store := state.NewMemoryStore()
	if err := store.Save(ctx, state.Record{ID: "session"}); err != nil {
		t.Fatal(err)
	}

	sessionState := state.New(store, "session")
	if err := sessionState.Set(ctx, workdir.StateKey, directory); err != nil {
		t.Fatal(err)
	}

	return agent.BuildContext{BuildRequest: agent.BuildRequest{State: sessionState}}
}
