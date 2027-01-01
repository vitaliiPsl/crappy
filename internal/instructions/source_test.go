package instructions_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/internal/instructions"
)

func TestSourceKeepsGlobalInstructionsSeparate(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	project := filepath.Join(root, "project")
	source := instructions.NewSource(root)

	if got := source.Global(); len(got) != 0 {
		t.Fatalf("missing global files produced %+v", got)
	}

	claude := writeInstruction(t, root, "CLAUDE.md", "Verify changes.")

	if got := source.Global(); !slices.Equal(got, []kit.Instruction{claude}) {
		t.Fatalf("expected CLAUDE.md alone, got %+v", got)
	}

	writeInstruction(t, root, "AGENTS.md", "  Keep replies brief.  ")
	projectFile := writeInstruction(t, project, "AGENTS.md", "Project guidance")

	want := []kit.Instruction{
		{Source: filepath.Join(root, "AGENTS.md"), Text: "Keep replies brief."},
		claude,
	}
	if got := source.Global(); !slices.Equal(got, want) {
		t.Fatalf("global = %+v, want %+v", got, want)
	}

	if local := source.Local(project); !slices.Equal(local, []kit.Instruction{projectFile}) {
		t.Fatalf("local = %+v", local)
	}
}

func TestSourceLoadsAncestorsInOrder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	directory := filepath.Join(root, "project")

	want := []kit.Instruction{
		writeInstruction(t, root, "AGENTS.md", "parent agents"),
		writeInstruction(t, root, "CLAUDE.md", "parent claude"),
		writeInstruction(t, directory, "AGENTS.md", "project agents"),
		writeInstruction(t, directory, "CLAUDE.md", "project claude"),
	}
	writeInstruction(t, filepath.Join(root, "sibling"), "AGENTS.md", "sibling instructions")
	writeInstruction(t, filepath.Join(directory, "nested"), "AGENTS.md", "nested instructions")

	source := instructions.NewSource(t.TempDir())
	if got := source.Local(directory); !slices.Equal(got, want) {
		t.Fatalf("local = %+v, want %+v", got, want)
	}
}

func TestSourceSkipsEmptyAndDirectoryEntries(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	writeInstruction(t, directory, "AGENTS.md", "  ")

	if err := os.Mkdir(filepath.Join(directory, "CLAUDE.md"), 0o700); err != nil {
		t.Fatal(err)
	}

	if files := instructions.NewSource(t.TempDir()).Local(directory); len(files) != 0 {
		t.Fatalf("unexpected files: %+v", files)
	}
}

func TestSourceLimitsLocalInstructions(t *testing.T) {
	t.Parallel()

	const limit = 64 * 1024

	root := t.TempDir()
	project := filepath.Join(root, "project")
	child := filepath.Join(project, "child")
	full := strings.Repeat("x", limit)
	writeInstruction(t, root, "AGENTS.md", full+"x")
	writeInstruction(t, root, "CLAUDE.md", full)
	writeInstruction(t, project, "AGENTS.md", full)
	writeInstruction(t, project, "CLAUDE.md", full)
	writeInstruction(t, child, "AGENTS.md", full)
	writeInstruction(t, child, "CLAUDE.md", "over total limit")

	files := instructions.NewSource(t.TempDir()).Local(child)
	if len(files) != 4 || files[0].Source != filepath.Join(root, "CLAUDE.md") || files[3].Source != filepath.Join(child, "AGENTS.md") {
		t.Fatalf("unexpected files: %d", len(files))
	}
}

func writeInstruction(t *testing.T, directory, name, content string) kit.Instruction {
	t.Helper()

	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return kit.Instruction{Source: path, Text: content}
}
