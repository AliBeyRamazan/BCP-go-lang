package thinking

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"brain/pkg/cortex"
	"brain/pkg/ml"
	"brain/pkg/types"
)

type ThinkingCortex struct {
	*cortex.BaseCortex
	memory *LocalMemory
	logic  *LocalLogic
}

func NewThinkingCortex(baseDir string, engine *ml.InferenceEngine, gemini *ml.GeminiClient, logger *slog.Logger) *ThinkingCortex {
	base, _ := cortex.NewBaseCortex(types.Thinking, baseDir, logger)
	return &ThinkingCortex{
		BaseCortex: base,
		memory:     NewLocalMemory(base),
		logic:      NewLocalLogic(engine, gemini),
	}
}

func (c *ThinkingCortex) ID() types.ModuleID { return types.Thinking }

func (c *ThinkingCortex) Process(ctx context.Context, signal types.Signal) types.ModuleResult {
	start := time.Now()
	signal, contractMeta := cortex.SanitizeSignal(signal, c.ID())

	thinkingResult := c.logic.ProcessCognitiveFlow(ctx, signal.Raw)
	detailedOutput := cortex.BuildSpecialistReport(
		"Cortex C - Logic Engine Report",
		thinkingResult.Output,
		[]string{
			"Hemisphere bias: " + thinkingResult.Analysis.HemisphereBias,
			"Reasoning steps generated: " + fmt.Sprintf("%d", len(thinkingResult.Analysis.ReasoningSteps)),
			"Self-consistency score: " + fmt.Sprintf("%.2f", thinkingResult.Analysis.SelfConsistencyScore),
		},
		cortex.CollectConditional(
			cortex.ConditionalItem{Condition: thinkingResult.Analysis.SelfConsistencyScore < 0.65, Message: "Reasoning paths show low self-consistency and should be cross-checked."},
			cortex.ConditionalItem{Condition: thinkingResult.Analysis.SynapticStrength < 0.45, Message: "Input embedding signal appears weak for high-confidence logical inference."},
		),
		[]string{
			"Use this module as the primary logical baseline during conflict resolution.",
			"Verify low-consistency reasoning against memory and regulation outputs before execution.",
		},
	)
	metadata := map[string]interface{}{
		"cognitive_strength":       thinkingResult.Analysis.SynapticStrength,
		"hemisphere_bias":          thinkingResult.Analysis.HemisphereBias,
		"reasoning_steps":          thinkingResult.Analysis.ReasoningSteps,
		"self_consistency_samples": thinkingResult.Analysis.SelfConsistencySamples,
		"self_consistency_score":   thinkingResult.Analysis.SelfConsistencyScore,
		"sampling_config":          thinkingResult.Analysis.SamplingConfig,
		"reasoning_config":         thinkingResult.Analysis.ReasoningConfig,
		"context_config":           thinkingResult.Analysis.ContextConfig,
	}
	for key, value := range contractMeta {
		metadata[key] = value
	}

	if err := c.memory.Store(signal.ID, []byte(fmt.Sprintf("%s|%f", detailedOutput, thinkingResult.Confidence))); err != nil {
		c.MarkFailure(err)
		metadata["storage_error"] = err.Error()
		return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, thinkingResult.Confidence, metadata, err)
	}

	c.MarkHealthy()
	return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, thinkingResult.Confidence, metadata, nil)
}

func (c *ThinkingCortex) Health() bool { return c.BaseCortex.Health() }
func (c *ThinkingCortex) Reset()       { c.BaseCortex.ResetState() }
