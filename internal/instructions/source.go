package instructions

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

const (
	maxFileBytes  = 64 * 1024
	maxTotalBytes = 256 * 1024
)

var fileNames = [...]string{"AGENTS.md", "CLAUDE.md"}

type Source struct {
	configDir string
}

func NewSource(configDir string) *Source {
	return &Source{configDir: filepath.Clean(configDir)}
}

func (s *Source) Global() []kit.Instruction {
	return loadFiles(s.configDir)
}

func (s *Source) Local(workdir string) []kit.Instruction {
	var directories []string

	directory := filepath.Clean(workdir)
	for {
		if directory != s.configDir {
			directories = append(directories, directory)
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}

		directory = parent
	}

	slices.Reverse(directories)

	return loadFiles(directories...)
}

func loadFiles(directories ...string) []kit.Instruction {
	var files []kit.Instruction

	total := 0
	for _, directory := range directories {
		for _, name := range fileNames {
			path := filepath.Join(directory, name)

			text := readFile(path)
			if text == "" || total+len(text) > maxTotalBytes {
				continue
			}

			files = append(files, kit.Instruction{Source: path, Text: text})
			total += len(text)
		}
	}

	return files
}

func readFile(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return ""
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(data))
}
