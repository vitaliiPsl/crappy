package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/harness/compaction/automatic"
	compactionexec "github.com/vitaliipsl/crappy/harness/compaction/executor"
	"github.com/vitaliipsl/crappy/harness/discovery"
	"github.com/vitaliipsl/crappy/harness/token"
	"github.com/vitaliipsl/crappy/internal/assistant"
	"github.com/vitaliipsl/crappy/internal/authorization"
	"github.com/vitaliipsl/crappy/internal/background"
	"github.com/vitaliipsl/crappy/internal/clients"
	"github.com/vitaliipsl/crappy/internal/config"
	"github.com/vitaliipsl/crappy/internal/instructions"
	"github.com/vitaliipsl/crappy/internal/mcp"
	mcpoauth "github.com/vitaliipsl/crappy/internal/mcp/oauth"
	"github.com/vitaliipsl/crappy/internal/memory"
	"github.com/vitaliipsl/crappy/internal/model"
	"github.com/vitaliipsl/crappy/internal/prompt"
	"github.com/vitaliipsl/crappy/internal/schedule"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/settings"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
	"github.com/vitaliipsl/crappy/internal/tools"
	"github.com/vitaliipsl/crappy/internal/tools/local"
)

type Runtime struct {
	harness  *harness.Harness
	services service.Services

	scheduler *schedule.Worker
	jobs      *background.Worker
	mcp       *mcp.Worker
}

func Open(ctx context.Context, settings settings.Settings) (*Runtime, error) {
	configuration, err := config.LoadFile(settings.ConfigPath)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	storage, err := jsonl.Open(ctx, settings.SessionsPath)
	if err != nil {
		return nil, fmt.Errorf("open session storage: %w", err)
	}

	models, err := model.NewRegistry(settings.Providers, settings.CredentialsPath)
	if err != nil {
		return nil, fmt.Errorf("create model registry: %w", err)
	}

	retry := model.Retry(settings.Retry)
	resolver := models.Resolver(configuration.ProviderID, configuration.ModelID, retry)

	instructionSource := instructions.NewSource(filepath.Dir(settings.ConfigPath))

	var authOptions []authorization.Option
	if cfg := settings.Authorization.Reviewer; cfg != nil {
		reviewModel := models.Resolver(cfg.ProviderID, cfg.ModelID, retry)
		contextResolver := authorization.NewResolver(storage.EntryStore(), instructionSource)
		reviewer := authorization.NewModelReviewer(reviewModel, contextResolver)
		authOptions = append(authOptions, authorization.WithReviewer(reviewer))
	}

	estimator := token.NewCharacterEstimator()

	compactor, err := compaction.NewCompactor(configuration.CompactionConfig(), resolver,
		compaction.WithEstimator(estimator),
	)
	if err != nil {
		return nil, fmt.Errorf("create compactor: %w", err)
	}

	automaticCompaction := automatic.New(compactor,
		automatic.WithEstimator(estimator),
		automatic.WithTrigger(automatic.WhenInputExceedsTokens(configuration.Compaction.ThresholdTokens)),
	)

	memories, err := memory.Open(ctx, settings.Memory)
	if err != nil {
		return nil, err
	}

	scheduleStore := schedule.NewJSONStore(filepath.Join(settings.SessionsPath, "schedules.json"))

	scheduleManager, err := schedule.NewManager(ctx, scheduleStore)
	if err != nil {
		return nil, fmt.Errorf("open schedules: %w", err)
	}

	jobManager, err := background.NewManager(settings.Tools.MaxBackgroundTimeout)
	if err != nil {
		return nil, fmt.Errorf("create background job manager: %w", err)
	}

	authorizer := mcpoauth.NewAuthorizer(settings.MCP.CredentialsPath)

	mcpManager, err := mcp.NewManager(settings.MCP, authorizer)
	if err != nil {
		return nil, fmt.Errorf("create MCP manager: %w", err)
	}

	agents := assistant.New(configuration, resolver,
		instructions.NewContributor(instructionSource),

		automaticCompaction,
		authorization.NewContributor(settings.Authorization.Policy, authOptions...),
		tools.NewOutputCap(settings.Tools.MaxOutputBytes, storage.PutBlob),
		tools.NewTimeout(settings.Tools, prompt.AskToolName),
		// Discovery registers tools first so it sees deferred markers before timeout wrapping.
		discovery.NewContributor(),

		local.NewContributor(jobManager),
		prompt.NewContributor(),
		memory.NewContributor(memories),
		schedule.NewContributor(scheduleManager),
		background.NewContributor(jobManager),
		mcp.NewContributor(mcpManager),
	)

	connections := clients.NewRegistry()

	h := harness.New(storage,
		harness.WithExecutor(agent.ExecutorName, agent.NewExecutor(agents)),
		harness.WithExecutor(compactionexec.ExecutorName, compactionexec.New(compactor)),
		harness.WithSubscriber(connections.BroadcastInteraction),
	)

	sessions := service.NewSessions(h, storage.SessionStore())
	runtime := &Runtime{
		harness: h,
		services: service.Services{
			Clients:      connections,
			Sessions:     sessions,
			Executions:   service.NewExecutions(h),
			Interactions: service.NewInteractions(h, storage.EntryStore()),
			Context:      service.NewContextInspector(h, storage.EntryStore(), agents, estimator),
			Usage:        service.NewUsage(storage),
			Model:        service.NewModel(configuration),
			Schedules:    service.NewSchedules(sessions, scheduleManager),
			MCP:          service.NewMCP(mcpManager),
		},
		scheduler: schedule.NewWorker(scheduleManager, schedule.NewExecutionDispatcher(h), settings.Scheduling.PollInterval),
		jobs:      background.NewWorker(jobManager, background.NewExecutionDispatcher(h)),
		mcp:       mcp.NewWorker(mcpManager, settings.MCP.PollInterval),
	}

	runtime.scheduler.Start()
	runtime.jobs.Start()
	runtime.mcp.Start()

	return runtime, nil
}

func (r *Runtime) Services() service.Services {
	return r.services
}

func (r *Runtime) Shutdown(ctx context.Context) error {
	schedulerErr := r.scheduler.Shutdown(ctx)
	jobsErr := r.jobs.Shutdown(ctx)
	harnessErr := r.harness.Shutdown(ctx)
	mcpErr := r.mcp.Shutdown(ctx)

	return errors.Join(schedulerErr, jobsErr, harnessErr, mcpErr)
}
