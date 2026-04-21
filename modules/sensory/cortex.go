package sensory

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"brain/pkg/cortex"
	"brain/pkg/ml"
	"brain/pkg/types"
)

type SensoryCortex struct {
	*cortex.BaseCortex
	memory *LocalMemory
	logic  *LocalLogic
}

func NewSensoryCortex(baseDir string, gemini *ml.GeminiClient, logger *slog.Logger) *SensoryCortex {
	base, _ := cortex.NewBaseCortex(types.Sensory, baseDir, logger)
	return &SensoryCortex{
		BaseCortex: base,
		memory:     NewLocalMemory(base),
		logic:      NewLocalLogic(gemini),
	}
}

func (c *SensoryCortex) ID() types.ModuleID { return types.Sensory }

func (c *SensoryCortex) Process(ctx context.Context, signal types.Signal) types.ModuleResult {
	start := time.Now()
	signal, contractMeta := cortex.SanitizeSignal(signal, c.ID())

	sensoryResult := c.logic.BrainPerceptionCycle(ctx, signal.Raw)
	detailedOutput := cortex.BuildSpecialistReport(
		"Cortex A - Sensory Processing Report",
		sensoryResult.Output,
		[]string{
			"Detected language: " + sensoryResult.Analysis.DetectedLanguage,
			"Token count: " + fmt.Sprintf("%d", sensoryResult.Analysis.TokenCount),
			"Normalized input prepared for downstream modules.",
		},
		cortex.CollectConditional(
			cortex.ConditionalItem{Condition: sensoryResult.Analysis.NoiseDetected, Message: "Input contains quality/noise issues."},
			cortex.ConditionalItem{Condition: !sensoryResult.Analysis.LanguageAccepted, Message: "Language detection confidence is below the accepted threshold."},
			cortex.ConditionalItem{Condition: sensoryResult.Analysis.Truncated, Message: "Input had to be truncated before deeper processing."},
		),
		[]string{
			"Use normalized input and lemma set as the canonical downstream representation.",
			"Treat ambiguity flags seriously if later modules disagree.",
		},
	)
	metadata := map[string]interface{}{
		"perception_gestalt_focus": true,
		"tokenizer_type":           sensoryResult.Analysis.TokenizerType,
		"max_token_length":         512,
		"vocab_size":               32000,
		"detected_language":        sensoryResult.Analysis.DetectedLanguage,
		"language_confidence":      sensoryResult.Analysis.LanguageConfidence,
		"language_accepted":        sensoryResult.Analysis.LanguageAccepted,
		"estimated_perplexity":     sensoryResult.Analysis.EstimatedPerplexity,
		"special_char_ratio":       sensoryResult.Analysis.SpecialCharRatio,
		"noise_detected":           sensoryResult.Analysis.NoiseDetected,
		"noise_reasons":            sensoryResult.Analysis.NoiseReasons,
		"normalized_input":         sensoryResult.Analysis.NormalizedInput,
		"token_count":              sensoryResult.Analysis.TokenCount,
		"truncated":                sensoryResult.Analysis.Truncated,
		"lemmas":                   sensoryResult.Analysis.Lemmas,
		"unicode_form":             sensoryResult.Analysis.UnicodeForm,
		"lemmatization_model":      sensoryResult.Analysis.LemmatizationModel,
	}
	for key, value := range contractMeta {
		metadata[key] = value
	}

	if err := c.memory.Store(signal.ID, []byte(detailedOutput)); err != nil {
		c.MarkFailure(err)
		metadata["storage_error"] = err.Error()
		return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, sensoryResult.Confidence, metadata, err)
	}

	c.MarkHealthy()
	return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, sensoryResult.Confidence, metadata, nil)
}

func (c *SensoryCortex) Health() bool { return c.BaseCortex.Health() }
func (c *SensoryCortex) Reset()       { c.BaseCortex.ResetState() }
