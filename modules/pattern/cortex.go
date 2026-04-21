package pattern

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

type PatternCortex struct {
	*cortex.BaseCortex
	memory *LocalMemory
	logic  *LocalLogic
}

func NewPatternCortex(baseDir string, engine *ml.InferenceEngine, store types.MemoryStore, logger *slog.Logger) *PatternCortex {
	base, _ := cortex.NewBaseCortex(types.Pattern, baseDir, logger)
	return &PatternCortex{
		BaseCortex: base,
		memory:     NewLocalMemory(base),
		logic:      NewLocalLogic(engine, store),
	}
}

func (c *PatternCortex) ID() types.ModuleID { return types.Pattern }

func (c *PatternCortex) Process(ctx context.Context, signal types.Signal) types.ModuleResult {
	start := time.Now()
	signal, contractMeta := cortex.SanitizeSignal(signal, c.ID())

	patternResult := c.logic.DetectPatterns(ctx, signal.Raw, signal.SessionID)
	patternLabels := make([]string, 0, len(patternResult.Analysis.DetectedPatterns))
	for _, match := range patternResult.Analysis.DetectedPatterns {
		patternLabels = append(patternLabels, match.Label)
	}
	intentLabels := make([]string, 0, len(patternResult.Analysis.Intents))
	for _, intent := range patternResult.Analysis.Intents {
		intentLabels = append(intentLabels, intent.Label)
	}
	detailedOutput := cortex.BuildSpecialistReport(
		"Cortex B - Pattern Recognition Report",
		patternResult.Output,
		[]string{
			"Detected patterns: " + strings.Join(patternLabels, ", "),
			"Detected intents: " + strings.Join(intentLabels, ", "),
			"Experience hits included: " + fmt.Sprintf("%d", len(patternResult.Analysis.ExperienceHits)),
		},
		cortex.CollectConditional(
			cortex.ConditionalItem{Condition: len(patternResult.Analysis.DetectedPatterns) == 0, Message: "No strong semantic cluster exceeded the matching threshold."},
			cortex.ConditionalItem{Condition: len(patternResult.Analysis.ExperienceHits) == 0, Message: "No similar memory experience was retrieved for reinforcement."},
		),
		[]string{
			"Use top intents as routing priors for central reasoning.",
			"Cross-check similar experiences against memory and decision outputs.",
		},
	)
	metadata := map[string]interface{}{
		"embedding_model":             patternResult.Analysis.EmbeddingConfig.Model,
		"embedding_dim":               patternResult.Analysis.EmbeddingConfig.EmbeddingDim,
		"pooling_strategy":            patternResult.Analysis.EmbeddingConfig.PoolingStrategy,
		"index_type":                  patternResult.Analysis.ANNConfig.IndexType,
		"similarity_metric":           patternResult.Analysis.ANNConfig.SimilarityMetric,
		"ef_search":                   patternResult.Analysis.ANNConfig.EfSearch,
		"intent_classifier":           patternResult.Analysis.IntentConfig.Classifier,
		"intent_confidence_threshold": patternResult.Analysis.IntentConfig.ConfidenceThreshold,
		"intent_multi_label":          patternResult.Analysis.IntentConfig.MultiLabel,
		"detected_patterns":           patternResult.Analysis.DetectedPatterns,
		"intents":                     patternResult.Analysis.Intents,
		"experience_hits":             patternResult.Analysis.ExperienceHits,
		"query_summary":               patternResult.Analysis.QuerySummary,
		"token_count":                 patternResult.Analysis.TokenCount,
	}
	for key, value := range contractMeta {
		metadata[key] = value
	}

	if err := c.memory.Store(signal.ID, []byte(detailedOutput)); err != nil {
		c.MarkFailure(err)
		metadata["storage_error"] = err.Error()
		return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, patternResult.Confidence, metadata, err)
	}

	c.MarkHealthy()
	return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, patternResult.Confidence, metadata, nil)
}

func (c *PatternCortex) Health() bool { return c.BaseCortex.Health() }
func (c *PatternCortex) Reset()       { c.BaseCortex.ResetState() }
