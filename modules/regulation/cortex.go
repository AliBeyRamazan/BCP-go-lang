package regulation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"brain/pkg/cortex"
	"brain/pkg/ml"
	"brain/pkg/types"
)

type RegulationCortex struct {
	*cortex.BaseCortex
	memory *LocalMemory
	logic  *LocalLogic
}

func NewRegulationCortex(baseDir string, gemini *ml.GeminiClient, logger *slog.Logger) *RegulationCortex {
	base, _ := cortex.NewBaseCortex(types.Regulation, baseDir, logger)
	return &RegulationCortex{
		BaseCortex: base,
		memory:     NewLocalMemory(base),
		logic:      NewLocalLogic(gemini),
	}
}

func (c *RegulationCortex) ID() types.ModuleID { return types.Regulation }

func (c *RegulationCortex) Process(ctx context.Context, signal types.Signal) types.ModuleResult {
	start := time.Now()
	signal, contractMeta := cortex.SanitizeSignal(signal, c.ID())

	regulationResult := c.logic.BrainRegulationCycle(ctx, signal)
	detailedOutput := cortex.BuildSpecialistReport(
		"Cortex D - Regulation Report",
		regulationResult.Output,
		[]string{
			"Sentiment class: " + regulationResult.Analysis.SentimentClass,
			"Dominant emotion: " + regulationResult.Analysis.DominantEmotion,
			"Urgency status: " + regulationResult.Analysis.UrgencyStatus,
			"Homeostasis: " + fmt.Sprintf("%.2f", regulationResult.Analysis.Homeostasis),
		},
		cortex.CollectConditional(
			cortex.ConditionalItem{Condition: regulationResult.Analysis.UrgencyStatus == "Critical", Message: "Critical urgency detected; central fusion should prioritize safe action."},
			cortex.ConditionalItem{Condition: regulationResult.Analysis.Homeostasis < 0.55, Message: "System balance is weak and may distort aggressive decisions."},
		),
		[]string{
			"Apply cautious response shaping when urgency or negative affect is elevated.",
			"Use regulation output as a governor over risky or irreversible actions.",
		},
	)
	metadata := map[string]interface{}{
		"homeostasis_level": regulationResult.Analysis.Homeostasis,
		"signal_balance":    "adaptive",
		"sentiment_config":  regulationResult.Analysis.SentimentConfig,
		"emotion_config":    regulationResult.Analysis.EmotionConfig,
		"urgency_config":    regulationResult.Analysis.UrgencyConfig,
		"sentiment_class":   regulationResult.Analysis.SentimentClass,
		"compound_score":    regulationResult.Analysis.CompoundScore,
		"dominant_emotion":  regulationResult.Analysis.DominantEmotion,
		"emotion_scores":    regulationResult.Analysis.EmotionScores,
		"urgency_score":     regulationResult.Analysis.UrgencyScore,
		"urgency_status":    regulationResult.Analysis.UrgencyStatus,
		"session_arousal":   regulationResult.Analysis.SessionArousal,
		"excitation":        regulationResult.Analysis.Excitation,
		"inhibition":        regulationResult.Analysis.Inhibition,
	}
	for key, value := range contractMeta {
		metadata[key] = value
	}

	if err := c.memory.Store(signal.ID, []byte(detailedOutput)); err != nil {
		c.MarkFailure(err)
		metadata["storage_error"] = err.Error()
		return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, regulationResult.Confidence, metadata, err)
	}

	c.MarkHealthy()
	return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, regulationResult.Confidence, metadata, nil)
}

func (c *RegulationCortex) Health() bool { return c.BaseCortex.Health() }
func (c *RegulationCortex) Reset()       { c.BaseCortex.ResetState() }
