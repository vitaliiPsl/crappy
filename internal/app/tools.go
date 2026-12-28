package app

import (
	"strings"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/discovery"
	"github.com/vitaliipsl/crappy/internal/mcp"
	"github.com/vitaliipsl/crappy/internal/prompt"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
	"github.com/vitaliipsl/crappy/internal/tools"
)

func newToolSetFactory(config tools.Config, storage *jsonl.Storage) agent.ToolSetFactory {
	capOutput := tools.OutputCap(config, storage.PutBlob)
	timeout := toolTimeout(config)

	return func(build agent.BuildContext) (kit.ToolSet, error) {
		registry := agent.NewToolSet(build, capOutput, timeout)

		return discovery.NewToolSet(registry, isMCPTool)
	}
}

func isMCPTool(tool kit.Tool) bool {
	return strings.HasPrefix(tool.Definition().Name, mcp.ToolPrefix)
}

func toolTimeout(config tools.Config) agent.ToolMiddleware {
	timeout := tools.Timeout(config)

	return func(build agent.BuildContext, underlying kit.Tool) (kit.Tool, error) {
		if underlying.Definition().Name == prompt.AskToolName {
			return underlying, nil
		}

		return timeout(build, underlying)
	}
}
