package agent

import (
	"context"
	"fmt"

	adkagent "github.com/vitaliiPsl/crappy-adk/agent"
	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/x/toolset"

	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session/state"
)

type BuildRequest struct {
	SessionID    string
	ExecutionID  string
	State        state.State
	History      *History
	Interactions interaction.Prompter
}

type ModelResolver interface {
	Resolve(context.Context) (kit.Model, error)
}

type Option func(*Factory)

func WithContributors(contributors ...Contributor) Option {
	return func(factory *Factory) {
		factory.contributors = append(factory.contributors, contributors...)
	}
}

type Factory struct {
	config       kit.AgentConfig
	models       ModelResolver
	contributors []Contributor
}

func New(config kit.AgentConfig, models ModelResolver, options ...Option) *Factory {
	factory := &Factory{
		config: config,
		models: models,
	}

	for _, option := range options {
		option(factory)
	}

	return factory
}

func (f *Factory) Build(ctx context.Context, request BuildRequest, extraOptions ...adkagent.Option) (kit.Agent, error) {
	model, err := f.models.Resolve(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve model: %w", err)
	}

	build := BuildContext{
		BuildRequest: request,
		Model:        model,
		ToolSet:      toolset.New(),
	}

	var options []adkagent.Option
	for i, contributor := range f.contributors {
		contribution, err := contributor.Contribute(ctx, build)
		if err != nil {
			return nil, fmt.Errorf("contributor %d: %w", i, err)
		}

		if contribution.ToolSet != nil {
			build.ToolSet = contribution.ToolSet
		}

		options = append(options,
			adkagent.WithInstructionsSource(contribution.Source, contribution.Instructions...),
			adkagent.WithTools(contribution.Tools...),
		)
		options = append(options, contribution.Options...)
	}

	built, err := adkagent.New(model, request.History,
		adkagent.WithConfig(f.config),
		adkagent.WithToolSet(build.ToolSet),
		adkagent.WithExtensions(options...),
		adkagent.WithExtensions(extraOptions...),
	)
	if err != nil {
		return nil, err
	}

	return built, nil
}
