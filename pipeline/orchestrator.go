package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"brain/core"
	"brain/modules/decision"
	"brain/modules/memory"
	"brain/modules/pattern"
	"brain/modules/planning"
	"brain/modules/regulation"
	"brain/modules/sensory"
	"brain/modules/thinking"
	"brain/pkg/ml"
	"brain/pkg/types"
)

// Orchestrator manages the end-to-end data flow through the AI Brain.
type Orchestrator struct {
	cfg        types.BrainConfig
	inputProc  *InputProcessor
	router     *core.Router
	integrator *core.Integrator
	memStore   types.MemoryStore
	channels   *PipelineChannels
	logger     *slog.Logger
	mu         sync.Mutex
	once       sync.Once
}

func NewOrchestrator(cfg types.BrainConfig, memStore types.MemoryStore, logger *slog.Logger) *Orchestrator {
	router := core.NewRouter(logger)
	engine := ml.NewInferenceEngineWithConfig(cfg)
	gemini := ml.NewGeminiClientWithConfig(cfg)
	baseDir := cfg.MemoryDir + "/cortex"

	// Register autonomous cortex modules.
	router.Register(thinking.NewThinkingCortex(baseDir, engine, gemini, logger))
	router.Register(pattern.NewPatternCortex(baseDir, engine, memStore, logger))
	router.Register(decision.NewDecisionCortex(baseDir, gemini, logger))
	router.Register(planning.NewPlanningCortex(baseDir, memStore, gemini, logger))
	router.Register(memory.NewMemoryCortex(baseDir, cfg, memStore, gemini, logger))
	router.Register(sensory.NewSensoryCortex(baseDir, gemini, logger))
	router.Register(regulation.NewRegulationCortex(baseDir, gemini, logger))

	return &Orchestrator{
		cfg:        cfg,
		inputProc:  NewInputProcessor(gemini),
		router:     router,
		integrator: core.NewIntegratorWithMeta(core.NewMetaBrain(gemini)),
		memStore:   memStore,
		channels:   NewPipelineChannels(100),
		logger:     logger,
	}
}

func (o *Orchestrator) Start(ctx context.Context) {
	o.once.Do(func() {
		moduleIDs := o.router.ModuleIDs()
		if len(moduleIDs) == 0 {
			o.logger.Error("AI Brain startup failed: no modules registered")
			return
		}

		o.logger.Info("Starting AI Brain Data Flow Pipeline...", "modules", moduleIDs, "count", len(moduleIDs))
		_ = o.memStore.Store(ctx, "system", "system", fmt.Sprintf("orchestrator started with %d modules", len(moduleIDs)))
	})
}

// Process handles a single signal through the full pipeline flow.
func (o *Orchestrator) Process(ctx context.Context, signal types.Signal) (types.FusionResult, error) {
	ctx = types.WithTenant(ctx, signal.TenantID)
	// FLOW 1: Input Stage -> AI Decomposition
	o.logger.Debug("pipeline phase 1: input processing", "signal_id", signal.ID)
	decomp, err := o.inputProc.Decompose(ctx, signal.Raw)
	if err == nil {
		signal.Decomposition = decomp
	}

	// FLOW 2: Routing Stage -> Parallel Cortex Execution
	o.logger.Debug("pipeline phase 2: cognitive routing", "signal_id", signal.ID)
	results, err := o.router.Route(ctx, signal)
	if err != nil {
		return types.FusionResult{}, err
	}

	// FLOW 3: Integration Stage -> Result Fusion
	o.logger.Debug("pipeline phase 3: result fusion", "signal_id", signal.ID)
	fusion, err := o.integrator.Fuse(ctx, signal, results)
	if err != nil {
		return types.FusionResult{}, err
	}

	// FLOW 4: Feedback Stage -> Global Memory Sync
	o.logger.Debug("pipeline phase 4: memory update", "signal_id", signal.ID)
	go o.syncGlobalMemory(fusion)

	return fusion, nil
}

func (o *Orchestrator) syncGlobalMemory(fusion types.FusionResult) {
	// Synchronizes module insights back into long-term storage
	o.logger.Debug("Syncing fusion result to global memory", "session_id", fusion.SessionID)

	ctx := types.WithTenant(context.Background(), fusion.TenantID)
	_ = o.memStore.Store(ctx, fusion.SessionID, "assistant", fusion.Response)

	o.logger.Info("Global memory sync complete", "session_id", fusion.SessionID)
}

func (o *Orchestrator) ModuleIDs() []types.ModuleID {
	return o.router.ModuleIDs()
}

func (o *Orchestrator) ModuleHealth() map[types.ModuleID]bool {
	return o.router.HealthSnapshot()
}
