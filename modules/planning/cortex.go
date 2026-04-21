package planning

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"brain/pkg/cortex"
	"brain/pkg/ml"
	"brain/pkg/types"
)

type PlanningCortex struct {
	*cortex.BaseCortex
	localMem *LocalMemory
	logic    *LocalLogic
	store    types.MemoryStore
}

func NewPlanningCortex(baseDir string, store types.MemoryStore, gemini *ml.GeminiClient, logger *slog.Logger) *PlanningCortex {
	base, _ := cortex.NewBaseCortex(types.Planning, baseDir, logger)
	return &PlanningCortex{
		BaseCortex: base,
		localMem:   NewLocalMemory(base),
		logic:      NewLocalLogic(gemini),
		store:      store,
	}
}

func (c *PlanningCortex) ID() types.ModuleID { return types.Planning }

func (c *PlanningCortex) Process(ctx context.Context, signal types.Signal) types.ModuleResult {
	start := time.Now()
	signal, contractMeta := cortex.SanitizeSignal(signal, c.ID())

	workingMemory, _ := c.store.Retrieve(ctx, signal.SessionID, 2)

	plan, confidence := c.logic.BrainPlanningCycle(ctx, signal.Raw, workingMemory)
	planSteps := extractPlanningHighlights(plan, 5)
	detailedOutput := cortex.BuildSpecialistReport(
		"Cortex G - Planning Engine Report",
		plan,
		[]string{
			"Working memory window attached to planning process.",
			"Detected execution steps: " + fmt.Sprintf("%d", len(planSteps)),
			"Planning confidence: " + fmt.Sprintf("%.2f", confidence),
		},
		cortex.CollectConditional(
			cortex.ConditionalItem{Condition: len(planSteps) < 3, Message: "Plan depth is shallow and may need refinement before execution."},
			cortex.ConditionalItem{Condition: strings.TrimSpace(workingMemory) == "", Message: "Planning proceeded with limited working memory context."},
		),
		append(planSteps, "Validate each step against regulation and decision constraints before execution."),
	)
	metadata := map[string]interface{}{
		"prefrontal_cortex_planning": "active",
		"working_memory":             workingMemory,
	}
	for key, value := range contractMeta {
		metadata[key] = value
	}

	if err := c.localMem.Store(signal.ID, []byte(detailedOutput)); err != nil {
		c.MarkFailure(err)
		metadata["storage_error"] = err.Error()
		return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, confidence, metadata, err)
	}

	c.MarkHealthy()
	return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, confidence, metadata, nil)
}

func extractPlanningHighlights(plan string, max int) []string {
	lines := strings.Split(plan, "\n")
	steps := make([]string, 0, max)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "-") || strings.HasPrefix(line, "*") || (len(line) > 2 && line[0] >= '0' && line[0] <= '9') {
			steps = append(steps, line)
		}
		if len(steps) == max {
			break
		}
	}
	return steps
}

func (c *PlanningCortex) Health() bool { return c.BaseCortex.Health() }
func (c *PlanningCortex) Reset()       { c.BaseCortex.ResetState() }
