package sensory

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"brain/pkg/ml"
)

type PerceptionSystem string

const (
	Holistic PerceptionSystem = "Right Hemisphere (Holistic)"
	Analytic PerceptionSystem = "Left Hemisphere (Analytic)"
)

type SensoryConfig struct {
	TokenizerType               string
	MaxTokenLength              int
	VocabSize                   int
	LanguageDetectorModel       string
	LanguageConfidenceThreshold float64
	PerplexityThreshold         float64
	SpecialCharRatioThreshold   float64
	UnicodeForm                 string
	LemmatizationModel          string
}

type SensoryAnalysis struct {
	OriginalInput         string   `json:"original_input"`
	NormalizedInput       string   `json:"normalized_input"`
	Tokens                []string `json:"tokens"`
	Lemmas                []string `json:"lemmas"`
	TokenCount            int      `json:"token_count"`
	Truncated             bool     `json:"truncated"`
	DetectedLanguage      string   `json:"detected_language"`
	LanguageConfidence    float64  `json:"language_confidence"`
	LanguageAccepted      bool     `json:"language_accepted"`
	EstimatedPerplexity   float64  `json:"estimated_perplexity"`
	SpecialCharRatio      float64  `json:"special_char_ratio"`
	NoiseDetected         bool     `json:"noise_detected"`
	NoiseReasons          []string `json:"noise_reasons"`
	TokenizerType         string   `json:"tokenizer_type"`
	UnicodeForm           string   `json:"unicode_form"`
	LemmatizationModel    string   `json:"lemmatization_model"`
	LanguageDetectorModel string   `json:"language_detector_model"`
}

type SensoryResult struct {
	Output     string
	Confidence float64
	Analysis   SensoryAnalysis
}

type SensoryEngine struct {
	gemini *ml.GeminiClient
	cfg    SensoryConfig
}

func NewSensoryEngine(gemini *ml.GeminiClient) *SensoryEngine {
	return &SensoryEngine{
		gemini: gemini,
		cfg: SensoryConfig{
			TokenizerType:               "BPE",
			MaxTokenLength:              512,
			VocabSize:                   32000,
			LanguageDetectorModel:       "heuristic-fasttext-style",
			LanguageConfidenceThreshold: 0.70,
			PerplexityThreshold:         500,
			SpecialCharRatioThreshold:   0.15,
			UnicodeForm:                 "NFKC",
			LemmatizationModel:          "heuristic-spacy-style",
		},
	}
}

func (e *SensoryEngine) ActivePerception(ctx context.Context, input string) SensoryResult {
	analysis := e.AnalyzeInput(input)
	confidence := e.scoreConfidence(analysis)

	prompt := fmt.Sprintf(`Simulate the human brain's Perception function.
Input Signal: %s

Preprocessing Summary:
- normalized_input: %s
- detected_language: %s
- language_confidence: %.2f
- language_accepted: %t
- token_count: %d
- truncated: %t
- special_char_ratio: %.3f
- estimated_perplexity: %.2f
- noise_detected: %t
- noise_reasons: %s
- tokenizer_type: %s
- lemmatized_keywords: %s

Tasks:
1. Interpret the core meaning after normalization.
2. Mention any quality or ambiguity issues if they affect understanding.
3. Provide a balanced analytic and holistic perception summary.

Respond with a concise perception synthesis.`, input, analysis.NormalizedInput, analysis.DetectedLanguage, analysis.LanguageConfidence, analysis.LanguageAccepted, analysis.TokenCount, analysis.Truncated, analysis.SpecialCharRatio, analysis.EstimatedPerplexity, analysis.NoiseDetected, strings.Join(analysis.NoiseReasons, ", "), analysis.TokenizerType, strings.Join(limitSlice(analysis.Lemmas, 12), ", "))

	perception := ""
	var err error
	if e.gemini != nil {
		perception, err = e.gemini.Ask(ctx, prompt)
	}
	if e.gemini == nil || err != nil {
		perception = e.fallbackPerception(analysis)
	}
	if strings.TrimSpace(perception) == "" {
		perception = e.fallbackPerception(analysis)
	}

	return SensoryResult{
		Output:     perception,
		Confidence: confidence,
		Analysis:   analysis,
	}
}

func (e *SensoryEngine) AnalyzeInput(input string) SensoryAnalysis {
	normalized := normalizeText(input)
	tokens := tokenize(normalized)
	truncated := false
	if len(tokens) > e.cfg.MaxTokenLength {
		tokens = tokens[:e.cfg.MaxTokenLength]
		truncated = true
	}

	lemmas := lemmatizeTokens(tokens)
	lang, langConfidence := detectLanguage(normalized)
	accepted := langConfidence >= e.cfg.LanguageConfidenceThreshold
	specialCharRatio := calculateSpecialCharRatio(normalized)
	perplexity := estimatePerplexity(tokens, specialCharRatio)

	noiseReasons := make([]string, 0)
	if specialCharRatio > e.cfg.SpecialCharRatioThreshold {
		noiseReasons = append(noiseReasons, "high_special_char_ratio")
	}
	if perplexity > e.cfg.PerplexityThreshold {
		noiseReasons = append(noiseReasons, "high_estimated_perplexity")
	}
	if !accepted {
		noiseReasons = append(noiseReasons, "low_language_confidence")
	}
	if len(tokens) == 0 {
		noiseReasons = append(noiseReasons, "empty_after_normalization")
	}

	return SensoryAnalysis{
		OriginalInput:         input,
		NormalizedInput:       normalized,
		Tokens:                tokens,
		Lemmas:                lemmas,
		TokenCount:            len(tokens),
		Truncated:             truncated,
		DetectedLanguage:      lang,
		LanguageConfidence:    langConfidence,
		LanguageAccepted:      accepted,
		EstimatedPerplexity:   perplexity,
		SpecialCharRatio:      specialCharRatio,
		NoiseDetected:         len(noiseReasons) > 0,
		NoiseReasons:          noiseReasons,
		TokenizerType:         e.cfg.TokenizerType,
		UnicodeForm:           e.cfg.UnicodeForm,
		LemmatizationModel:    e.cfg.LemmatizationModel,
		LanguageDetectorModel: e.cfg.LanguageDetectorModel,
	}
}

func (e *SensoryEngine) scoreConfidence(analysis SensoryAnalysis) float64 {
	score := 0.98
	if !analysis.LanguageAccepted {
		score -= 0.18
	}
	if analysis.NoiseDetected {
		score -= 0.22
	}
	if analysis.Truncated {
		score -= 0.08
	}
	if analysis.SpecialCharRatio > 0 {
		score -= math.Min(analysis.SpecialCharRatio*0.35, 0.12)
	}
	if analysis.TokenCount == 0 {
		score = 0.2
	}
	if score < 0.1 {
		score = 0.1
	}
	return score
}

func (e *SensoryEngine) fallbackPerception(analysis SensoryAnalysis) string {
	if analysis.NoiseDetected {
		return fmt.Sprintf("Signal requires cleanup before deeper reasoning. Normalized input: %s", analysis.NormalizedInput)
	}
	return fmt.Sprintf("Core signal detected in %s: %s", analysis.DetectedLanguage, analysis.NormalizedInput)
}

func (e *SensoryEngine) ContextWeighting(input string) float64 {
	if len(input) > 100 {
		return 0.85
	}
	return 0.98
}

func normalizeText(input string) string {
	input = strings.ToValidUTF8(input, "")
	input = repairCommonMojibake(input)
	input = strings.ToLower(strings.TrimSpace(input))
	spaceRe := regexp.MustCompile(`\s+`)
	return spaceRe.ReplaceAllString(input, " ")
}

func tokenize(input string) []string {
	if input == "" {
		return nil
	}
	return strings.FieldsFunc(input, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func lemmatizeTokens(tokens []string) []string {
	lemmas := make([]string, 0, len(tokens))
	seen := make(map[string]struct{}, len(tokens))
	for _, token := range tokens {
		lemma := simpleLemma(token)
		if lemma == "" {
			continue
		}
		if _, ok := seen[lemma]; ok {
			continue
		}
		seen[lemma] = struct{}{}
		lemmas = append(lemmas, lemma)
	}
	return lemmas
}

func simpleLemma(token string) string {
	suffixes := []string{"lar", "ler", "lari", "leri", "larin", "lerin", "nin", "nun", "dan", "den", "dir", "dur", "ing", "edly", "ed", "ly", "s"}
	for _, suffix := range suffixes {
		if strings.HasSuffix(token, suffix) && len(token) > len(suffix)+2 {
			return strings.TrimSuffix(token, suffix)
		}
	}
	return token
}

func detectLanguage(input string) (string, float64) {
	azerbaijaniHints := []string{
		"və", "ve", "üçün", "ucun", "mən", "men", "sən", "sen", "kimi", "qədər", "qeder", "ilə", "ile",
		"bir", "bu", "salam", "imtahan", "qiymət", "qiymet", "səbəb", "sebeb", "cinayət", "cinayet",
		"hüquq", "huquq", "dəfə", "defe", "əla", "ela", "zəif", "zeif", "nə", "ne", "ola",
	}
	englishHints := []string{"the", "and", "for", "with", "this", "that", "hello", "plan", "system", "why", "because"}
	turkishHints := []string{"ve", "için", "icin", "ben", "sen", "gibi", "merhaba", "bir", "bu", "sınav", "sinav", "neden", "hukuk"}

	scores := map[string]float64{
		"az": scoreLanguageHints(input, azerbaijaniHints),
		"en": scoreLanguageHints(input, englishHints),
		"tr": scoreLanguageHints(input, turkishHints),
	}

	if strings.ContainsAny(input, "əğıöüşıçƏĞIİÖÜŞÇ") {
		scores["az"] += 3.0
	}
	if strings.Contains(input, " hüquq") || strings.Contains(input, " cinayət") || strings.Contains(input, " qiymət") {
		scores["az"] += 2.5
	}

	type pair struct {
		lang  string
		score float64
	}
	items := make([]pair, 0, len(scores))
	for lang, score := range scores {
		items = append(items, pair{lang: lang, score: score})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].score > items[j].score
	})

	best := items[0]
	total := 0.0
	for _, item := range items {
		total += item.score
	}
	if best.score == 0 {
		return "unknown", 0.3
	}
	confidence := best.score / math.Max(total, best.score)
	if confidence < 0.3 {
		confidence = 0.3
	}
	if confidence > 0.99 {
		confidence = 0.99
	}
	return best.lang, confidence
}

func repairCommonMojibake(input string) string {
	replacer := strings.NewReplacer(
		"Ã¼", "ü",
		"Ã¶", "ö",
		"Ä±", "ı",
		"ÅŸ", "ş",
		"Ã§", "ç",
		"É™", "ə",
		"ÄŸ", "ğ",
		"Ãœ", "Ü",
		"Ã–", "Ö",
		"Ä°", "İ",
		"Å", "Ş",
		"Ã‡", "Ç",
	)
	return replacer.Replace(input)
}

func scoreLanguageHints(input string, hints []string) float64 {
	score := 0.0
	for _, hint := range hints {
		if strings.Contains(input, hint) {
			score += 1.0
		}
	}
	return score
}

func calculateSpecialCharRatio(input string) float64 {
	if input == "" {
		return 0
	}
	total := 0
	special := 0
	for _, r := range input {
		if unicode.IsSpace(r) {
			continue
		}
		total++
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			special++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(special) / float64(total)
}

func estimatePerplexity(tokens []string, specialCharRatio float64) float64 {
	if len(tokens) == 0 {
		return 900
	}

	unique := make(map[string]struct{}, len(tokens))
	totalChars := 0
	shortTokens := 0
	for _, token := range tokens {
		unique[token] = struct{}{}
		totalChars += len(token)
		if len(token) <= 2 {
			shortTokens++
		}
	}

	diversity := float64(len(unique)) / float64(len(tokens))
	avgLen := float64(totalChars) / float64(len(tokens))
	shortRatio := float64(shortTokens) / float64(len(tokens))

	perplexity := 45.0
	perplexity += float64(len(tokens)) * 0.55
	perplexity += diversity * 85
	perplexity += specialCharRatio * 600
	perplexity += shortRatio * 120
	perplexity -= avgLen * 5
	if perplexity < 10 {
		perplexity = 10
	}
	return perplexity
}

func limitSlice(values []string, max int) []string {
	if len(values) <= max {
		return values
	}
	return values[:max]
}
