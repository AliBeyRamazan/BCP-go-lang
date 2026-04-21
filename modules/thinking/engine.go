package thinking

import (
	"context"
	"fmt"
	"strings"

	"brain/pkg/ml"
)

type LLMSamplingConfig struct {
	Temperature float64 `json:"temperature"`
	TopP        float64 `json:"top_p"`
	MinP        float64 `json:"min_p"`
}

type ReasoningStrategyConfig struct {
	MaxReasoningSteps      int `json:"max_reasoning_steps"`
	SelfConsistencySamples int `json:"self_consistency_samples"`
}

type ContextManagementConfig struct {
	ContextWindow   int `json:"context_window"`
	MaxOutputTokens int `json:"max_output_tokens"`
}

type ThinkingAnalysis struct {
	SamplingConfig         LLMSamplingConfig       `json:"sampling_config"`
	ReasoningConfig        ReasoningStrategyConfig `json:"reasoning_config"`
	ContextConfig          ContextManagementConfig `json:"context_config"`
	HemisphereBias         string                  `json:"hemisphere_bias"`
	ReasoningSteps         []string                `json:"reasoning_steps"`
	SelfConsistencySamples []string                `json:"self_consistency_samples"`
	SelectedReasoning      string                  `json:"selected_reasoning"`
	SelfConsistencyScore   float64                 `json:"self_consistency_score"`
	SynapticStrength       float64                 `json:"synaptic_strength"`
}

type ThinkingResult struct {
	Output     string
	Confidence float64
	Analysis   ThinkingAnalysis
}

type ThinkingEngine struct {
	gemini          *ml.GeminiClient
	engine          *ml.InferenceEngine
	samplingConfig  LLMSamplingConfig
	reasoningConfig ReasoningStrategyConfig
	contextConfig   ContextManagementConfig
}

func NewThinkingEngine(gemini *ml.GeminiClient, engine *ml.InferenceEngine) *ThinkingEngine {
	return &ThinkingEngine{
		gemini: gemini,
		engine: engine,
		samplingConfig: LLMSamplingConfig{
			Temperature: 0.3,
			TopP:        0.92,
			MinP:        0.08,
		},
		reasoningConfig: ReasoningStrategyConfig{
			MaxReasoningSteps:      7,
			SelfConsistencySamples: 3,
		},
		contextConfig: ContextManagementConfig{
			ContextWindow:   32768,
			MaxOutputTokens: 1024,
		},
	}
}

func (e *ThinkingEngine) BrainThink(ctx context.Context, input string) ThinkingResult {
	bias := e.AnalyzeHemispheres(input)
	steps := e.buildReasoningSteps(input)
	samples := e.generateReasoningSamples(input, steps, bias)
	selected, consistency := e.selectConsistentReasoning(ctx, samples)

	finalReasoning := e.composeReasoning(ctx, input, bias, steps, selected)
	embedding, _ := e.engine.Embed(ctx, input)
	strength := e.calculateSynapticStrength(embedding)
	confidence := strength*0.6 + consistency*0.4
	if confidence > 0.99 {
		confidence = 0.99
	}

	return ThinkingResult{
		Output:     fmt.Sprintf("[%s]\n%s", bias, finalReasoning),
		Confidence: confidence,
		Analysis: ThinkingAnalysis{
			SamplingConfig:         e.samplingConfig,
			ReasoningConfig:        e.reasoningConfig,
			ContextConfig:          e.contextConfig,
			HemisphereBias:         bias,
			ReasoningSteps:         steps,
			SelfConsistencySamples: samples,
			SelectedReasoning:      selected,
			SelfConsistencyScore:   consistency,
			SynapticStrength:       strength,
		},
	}
}

func (e *ThinkingEngine) buildReasoningSteps(input string) []string {
	keywords := tokenizeReasoning(input)
	if len(keywords) > 6 {
		keywords = keywords[:6]
	}

	steps := []string{
		"Clarify the main objective and constraints in the request.",
		"Extract the strongest semantic cues and relevant keywords.",
		"Evaluate likely risks, trade-offs, and missing context.",
		"Compare plausible solution paths before choosing a direction.",
		"Form a concise logical conclusion tied to the evidence.",
	}

	if len(keywords) > 0 {
		steps = append(steps, "Prioritize these focus terms: "+strings.Join(keywords, ", ")+".")
	}
	if len(steps) > e.reasoningConfig.MaxReasoningSteps {
		steps = steps[:e.reasoningConfig.MaxReasoningSteps]
	}
	return steps
}

func (e *ThinkingEngine) generateReasoningSamples(input string, steps []string, bias string) []string {
	samples := make([]string, 0, e.reasoningConfig.SelfConsistencySamples)
	angles := []string{
		"prioritize direct execution with low-risk reasoning",
		"prioritize structured analysis before execution",
		"prioritize missing-context detection and reversible steps",
	}

	for i := 0; i < e.reasoningConfig.SelfConsistencySamples; i++ {
		angle := angles[i%len(angles)]
		samples = append(samples, fmt.Sprintf("%s; bias=%s; steps=%d; input=%s", angle, bias, len(steps), summarizeInput(input, 16)))
	}
	return samples
}

func (e *ThinkingEngine) selectConsistentReasoning(ctx context.Context, samples []string) (string, float64) {
	if len(samples) == 0 {
		return "No reasoning sample generated.", 0.2
	}

	selected := samples[0]
	if len(samples) == 1 {
		return selected, 0.95
	}

	total := 0.0
	comparisons := 0.0
	for i := 0; i < len(samples); i++ {
		for j := i + 1; j < len(samples); j++ {
			a, _ := e.engine.Embed(ctx, samples[i])
			b, _ := e.engine.Embed(ctx, samples[j])
			total += float64(e.engine.CosineSimilarity(a, b))
			comparisons++
		}
	}

	score := 0.65
	if comparisons > 0 {
		score = total / comparisons
	}
	if score < 0.2 {
		score = 0.2
	}
	return selected, score
}

func (e *ThinkingEngine) composeReasoning(ctx context.Context, input, bias string, steps []string, selected string) string {
	if e.gemini == nil {
		return e.fallbackReasoning(input, steps, selected)
	}

	prompt := fmt.Sprintf(`Act as Cortex C: Logic Engine.
Sampling config: temperature=%.2f, top_p=%.2f, min_p=%.2f
Reasoning config: max_steps=%d, self_consistency_samples=%d
Context config: context_window=%d, max_output_tokens=%d
Hemisphere bias: %s
Reasoning steps:
- %s
Selected self-consistent reasoning path: %s
Input: %s

Provide a concise logical analysis with a clear conclusion.`, e.samplingConfig.Temperature, e.samplingConfig.TopP, e.samplingConfig.MinP, e.reasoningConfig.MaxReasoningSteps, e.reasoningConfig.SelfConsistencySamples, e.contextConfig.ContextWindow, e.contextConfig.MaxOutputTokens, bias, strings.Join(steps, "\n- "), selected, input)

	response, err := e.gemini.Ask(ctx, prompt)
	if err != nil || strings.TrimSpace(response) == "" {
		return e.fallbackReasoning(input, steps, selected)
	}
	return response
}

func (e *ThinkingEngine) fallbackReasoning(input string, steps []string, selected string) string {
	return fmt.Sprintf("Reasoned summary: %s Steps considered: %s Selected path: %s", summarizeInput(input, 24), strings.Join(steps, " | "), selected)
}

func (e *ThinkingEngine) calculateSynapticStrength(embeddings []float32) float64 {
	if len(embeddings) == 0 {
		return 0.2
	}

	var sum float64
	for _, v := range embeddings {
		sum += float64(v)
	}
	avg := sum / float64(len(embeddings))

	strength := 0.7 + (avg * 0.3)
	if strength > 0.99 {
		strength = 0.99
	}
	if strength < 0.2 {
		strength = 0.2
	}
	return strength
}

func (e *ThinkingEngine) AnalyzeHemispheres(input string) string {
	creativeKeywords := []string{"yaradiciliq", "incəsənət", "rəng", "xəyal", "musiqi", "design"}
	analyticalKeywords := []string{"mentiq", "rəqəm", "analiz", "hesab", "fakt", "architecture", "debug"}

	inputLower := strings.ToLower(input)
	creativeScore := 0
	analyticalScore := 0

	for _, k := range creativeKeywords {
		if strings.Contains(inputLower, k) {
			creativeScore++
		}
	}
	for _, k := range analyticalKeywords {
		if strings.Contains(inputLower, k) {
			analyticalScore++
		}
	}

	if creativeScore > analyticalScore {
		return "Right Hemisphere (Creative) Dominant"
	}
	return "Left Hemisphere (Analytical) Dominant"
}

func tokenizeReasoning(input string) []string {
	return strings.FieldsFunc(strings.ToLower(input), func(r rune) bool {
		return r == ' ' || r == ',' || r == '.' || r == ':' || r == ';' || r == '\n' || r == '\t'
	})
}

func summarizeInput(input string, maxWords int) string {
	parts := strings.Fields(input)
	if len(parts) <= maxWords {
		return strings.Join(parts, " ")
	}
	return strings.Join(parts[:maxWords], " ") + "..."
}
