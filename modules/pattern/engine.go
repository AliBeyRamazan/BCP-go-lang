package pattern

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"brain/pkg/ml"
	"brain/pkg/types"
)

type EmbeddingConfig struct {
	Model           string `json:"model"`
	EmbeddingDim    int    `json:"embedding_dim"`
	PoolingStrategy string `json:"pooling_strategy"`
}

type ANNConfig struct {
	IndexType        string `json:"index_type"`
	SimilarityMetric string `json:"similarity_metric"`
	EfSearch         int    `json:"ef_search"`
}

type IntentConfig struct {
	Classifier          string  `json:"classifier"`
	ConfidenceThreshold float64 `json:"confidence_threshold"`
	MultiLabel          bool    `json:"multi_label"`
}

type IntentMatch struct {
	Label      string   `json:"label"`
	Confidence float64  `json:"confidence"`
	Triggers   []string `json:"triggers"`
}

type PatternMatch struct {
	Label      string  `json:"label"`
	Similarity float64 `json:"similarity"`
}

type ExperienceMatch struct {
	Summary string  `json:"summary"`
	Score   float64 `json:"score"`
}

type PatternAnalysis struct {
	EmbeddingConfig  EmbeddingConfig   `json:"embedding_config"`
	ANNConfig        ANNConfig         `json:"ann_config"`
	IntentConfig     IntentConfig      `json:"intent_config"`
	TokenCount       int               `json:"token_count"`
	EmbeddingDim     int               `json:"embedding_dim"`
	DetectedPatterns []PatternMatch    `json:"detected_patterns"`
	Intents          []IntentMatch     `json:"intents"`
	ExperienceHits   []ExperienceMatch `json:"experience_hits"`
	QuerySummary     string            `json:"query_summary"`
}

type PatternResult struct {
	Output     string
	Confidence float64
	Analysis   PatternAnalysis
}

type PatternEngine struct {
	inference    *ml.InferenceEngine
	store        types.MemoryStore
	embeddingCfg EmbeddingConfig
	annCfg       ANNConfig
	intentCfg    IntentConfig
}

func NewPatternEngine(inference *ml.InferenceEngine, store types.MemoryStore) *PatternEngine {
	return &PatternEngine{
		inference: inference,
		store:     store,
		embeddingCfg: EmbeddingConfig{
			Model:           "E5-large-v2-style-local",
			EmbeddingDim:    1024,
			PoolingStrategy: "mean",
		},
		annCfg: ANNConfig{
			IndexType:        "HNSW",
			SimilarityMetric: "cosine",
			EfSearch:         128,
		},
		intentCfg: IntentConfig{
			Classifier:          "softmax-layer-bert-style",
			ConfidenceThreshold: 0.78,
			MultiLabel:          true,
		},
	}
}

func (e *PatternEngine) Analyze(ctx context.Context, input, sessionID string) PatternResult {
	coreInput := extractPatternSubject(input)
	tokens := tokenizePatternInput(coreInput)
	vector, _ := e.inference.EmbedWithDimension(ctx, coreInput, e.embeddingCfg.EmbeddingDim)

	patterns := e.detectSemanticPatterns(ctx, coreInput, vector)
	intents := e.classifyIntents(coreInput)
	experiences := e.retrieveSimilarExperiences(ctx, coreInput)

	confidence := e.computeConfidence(patterns, intents, experiences)
	analysis := PatternAnalysis{
		EmbeddingConfig:  e.embeddingCfg,
		ANNConfig:        e.annCfg,
		IntentConfig:     e.intentCfg,
		TokenCount:       len(tokens),
		EmbeddingDim:     len(vector),
		DetectedPatterns: patterns,
		Intents:          intents,
		ExperienceHits:   experiences,
		QuerySummary:     summarizePatternQuery(patterns, intents, experiences),
	}

	return PatternResult{
		Output:     renderPatternOutput(analysis),
		Confidence: confidence,
		Analysis:   analysis,
	}
}

func (e *PatternEngine) detectSemanticPatterns(ctx context.Context, input string, queryVector []float32) []PatternMatch {
	prototypes := map[string]string{
		"planning_request":       "create a plan with steps and strategy",
		"debugging_request":      "fix error bug failing test stack trace issue",
		"knowledge_request":      "explain concept summarize describe system architecture",
		"implementation_request": "implement feature build module add functionality",
		"decision_request":       "choose compare best option decide recommendation",
		"memory_recall":          "remember previous conversation past experience context history",
	}

	matches := make([]PatternMatch, 0, len(prototypes))
	for label, prototype := range prototypes {
		prototypeVector, _ := e.inference.EmbedWithDimension(ctx, prototype, e.embeddingCfg.EmbeddingDim)
		similarity := float64(e.inference.CosineSimilarity(queryVector, prototypeVector))
		lexicalBoost := lexicalOverlapScore(input, prototype)
		similarity = similarity*0.72 + lexicalBoost*0.28
		if similarity >= 0.42 {
			matches = append(matches, PatternMatch{
				Label:      label,
				Similarity: similarity,
			})
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].Similarity > matches[j].Similarity
	})
	if len(matches) > 4 {
		matches = matches[:4]
	}
	return matches
}

func (e *PatternEngine) classifyIntents(input string) []IntentMatch {
	intentLexicon := map[string][]string{
		"plan":     {"plan", "step", "roadmap", "strategy", "algorithm"},
		"debug":    {"bug", "error", "fix", "test", "failure", "issue"},
		"explain":  {"explain", "analyze", "what", "how", "why", "architecture"},
		"build":    {"add", "implement", "create", "build", "write"},
		"compare":  {"compare", "best", "choose", "decision", "recommend"},
		"remember": {"remember", "history", "context", "past", "before"},
	}

	inputLower := strings.ToLower(input)
	matches := make([]IntentMatch, 0)
	for label, triggers := range intentLexicon {
		hits := make([]string, 0)
		for _, trigger := range triggers {
			if strings.Contains(inputLower, trigger) {
				hits = append(hits, trigger)
			}
		}
		if len(hits) == 0 {
			continue
		}

		confidence := 0.68 + float64(len(hits))*0.12
		if confidence > 0.98 {
			confidence = 0.98
		}
		if confidence >= e.intentCfg.ConfidenceThreshold {
			matches = append(matches, IntentMatch{
				Label:      label,
				Confidence: confidence,
				Triggers:   hits,
			})
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].Confidence > matches[j].Confidence
	})

	if !e.intentCfg.MultiLabel && len(matches) > 1 {
		return matches[:1]
	}
	return matches
}

func (e *PatternEngine) retrieveSimilarExperiences(ctx context.Context, input string) []ExperienceMatch {
	raw, err := e.store.Search(ctx, input, 3)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}

	lines := strings.Split(raw, "\n")
	matches := make([]ExperienceMatch, 0, len(lines))
	score := 0.92
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if shouldSkipExperienceLine(line) {
			continue
		}
		relevance := lexicalOverlapScore(input, line)
		if relevance < 0.18 {
			continue
		}
		matches = append(matches, ExperienceMatch{
			Summary: line,
			Score:   score*0.6 + relevance*0.4,
		})
		score -= 0.1
	}
	return matches
}

func (e *PatternEngine) computeConfidence(patterns []PatternMatch, intents []IntentMatch, experiences []ExperienceMatch) float64 {
	score := 0.45
	if len(patterns) > 0 {
		score += patterns[0].Similarity * 0.3
	}
	if len(intents) > 0 {
		score += intents[0].Confidence * 0.2
	}
	if len(experiences) > 0 {
		score += experiences[0].Score * 0.1
	}
	if score > 0.99 {
		score = 0.99
	}
	return score
}

func renderPatternOutput(analysis PatternAnalysis) string {
	parts := make([]string, 0, 3)

	if len(analysis.DetectedPatterns) > 0 {
		labels := make([]string, 0, len(analysis.DetectedPatterns))
		for _, match := range analysis.DetectedPatterns {
			labels = append(labels, fmt.Sprintf("%s(%.2f)", match.Label, match.Similarity))
		}
		parts = append(parts, "Patterns: "+strings.Join(labels, ", "))
	}

	if len(analysis.Intents) > 0 {
		labels := make([]string, 0, len(analysis.Intents))
		for _, intent := range analysis.Intents {
			labels = append(labels, fmt.Sprintf("%s(%.2f)", intent.Label, intent.Confidence))
		}
		parts = append(parts, "Intents: "+strings.Join(labels, ", "))
	}

	if len(analysis.ExperienceHits) > 0 {
		summaries := make([]string, 0, len(analysis.ExperienceHits))
		for _, hit := range analysis.ExperienceHits {
			summaries = append(summaries, hit.Summary)
		}
		parts = append(parts, "Similar experience: "+strings.Join(summaries, " | "))
	}

	if len(parts) == 0 {
		return "No strong semantic pattern or intent cluster detected."
	}
	return strings.Join(parts, "\n")
}

func summarizePatternQuery(patterns []PatternMatch, intents []IntentMatch, experiences []ExperienceMatch) string {
	parts := make([]string, 0, 3)
	if len(patterns) > 0 {
		parts = append(parts, "top_pattern="+patterns[0].Label)
	}
	if len(intents) > 0 {
		parts = append(parts, "top_intent="+intents[0].Label)
	}
	if len(experiences) > 0 {
		parts = append(parts, "experience_hits=available")
	}
	return strings.Join(parts, ", ")
}

func tokenizePatternInput(input string) []string {
	return strings.FieldsFunc(strings.ToLower(input), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func lexicalOverlapScore(input, prototype string) float64 {
	inputTokens := tokenizePatternInput(input)
	prototypeTokens := tokenizePatternInput(prototype)
	if len(inputTokens) == 0 || len(prototypeTokens) == 0 {
		return 0
	}

	inputSet := make(map[string]struct{}, len(inputTokens))
	for _, token := range inputTokens {
		inputSet[token] = struct{}{}
	}

	matches := 0
	for _, token := range prototypeTokens {
		if _, ok := inputSet[token]; ok {
			matches++
		}
	}

	return float64(matches) / float64(len(prototypeTokens))
}

func shouldSkipExperienceLine(line string) bool {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "central meta-brain final report"):
		return true
	case strings.Contains(lower, "previous analytical report available"):
		return true
	case strings.Contains(lower, "initial synthesis report"):
		return true
	case strings.Contains(lower, "confidence matrix"):
		return true
	case strings.Contains(lower, "risk matrix"):
		return true
	case strings.Contains(lower, "evidence map"):
		return true
	case len(line) > 260:
		return true
	default:
		return false
	}
}

func extractPatternSubject(input string) string {
	input = strings.TrimSpace(input)
	lower := strings.ToLower(input)
	prefixes := []string{
		"detect semantic patterns, intents, and similar experiences, then report the strongest matches for:",
		"analyze semantic patterns and similar experiences for:",
		"pattern analysis for:",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(input[len(prefix):])
		}
	}
	return input
}
