package regulation

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"

	"brain/pkg/ml"
	"brain/pkg/types"
)

type SentimentConfig struct {
	Model                  string  `json:"model"`
	SentimentClasses       int     `json:"sentiment_classes"`
	CompoundScoreThreshold float64 `json:"compound_score_threshold"`
}

type EmotionConfig struct {
	Taxonomy       string  `json:"taxonomy"`
	IntensityScale string  `json:"intensity_scale"`
	DecayRate      float64 `json:"decay_rate"`
}

type UrgencyConfig struct {
	UrgencyThreshold float64 `json:"urgency_threshold"`
	LexicalWeight    float64 `json:"lexical_weight"`
	ContextualWeight float64 `json:"contextual_weight"`
}

type EmotionScore struct {
	Label     string  `json:"label"`
	Intensity float64 `json:"intensity"`
}

type RegulationAnalysis struct {
	SentimentConfig SentimentConfig `json:"sentiment_config"`
	EmotionConfig   EmotionConfig   `json:"emotion_config"`
	UrgencyConfig   UrgencyConfig   `json:"urgency_config"`
	SentimentClass  string          `json:"sentiment_class"`
	CompoundScore   float64         `json:"compound_score"`
	EmotionScores   []EmotionScore  `json:"emotion_scores"`
	DominantEmotion string          `json:"dominant_emotion"`
	UrgencyScore    float64         `json:"urgency_score"`
	UrgencyStatus   string          `json:"urgency_status"`
	SessionArousal  float64         `json:"session_arousal"`
	Excitation      float64         `json:"excitation"`
	Inhibition      float64         `json:"inhibition"`
	Homeostasis     float64         `json:"homeostasis"`
}

type RegulationResult struct {
	Output     string
	Confidence float64
	Analysis   RegulationAnalysis
}

type SystemStatus struct {
	Homeostasis float64 `json:"homeostasis"`
	Excitation  float64 `json:"excitation"`
	Inhibition  float64 `json:"inhibition"`
}

type RegulationEngine struct {
	gemini          *ml.GeminiClient
	sentimentConfig SentimentConfig
	emotionConfig   EmotionConfig
	urgencyConfig   UrgencyConfig
	stateMu         sync.Mutex
	sessionArousal  map[string]float64
}

func NewRegulationEngine(gemini *ml.GeminiClient) *RegulationEngine {
	return &RegulationEngine{
		gemini: gemini,
		sentimentConfig: SentimentConfig{
			Model:                  "RoBERTa-base-sentiment+VADER-style",
			SentimentClasses:       5,
			CompoundScoreThreshold: 0.05,
		},
		emotionConfig: EmotionConfig{
			Taxonomy:       "Ekman-6",
			IntensityScale: "0.0-1.0",
			DecayRate:      0.90,
		},
		urgencyConfig: UrgencyConfig{
			UrgencyThreshold: 0.70,
			LexicalWeight:    0.4,
			ContextualWeight: 0.6,
		},
		sessionArousal: make(map[string]float64),
	}
}

func (e *RegulationEngine) HomeostaticControl(ctx context.Context, signal types.Signal) RegulationResult {
	compound := e.computeCompoundScore(signal.Raw)
	sentimentClass := e.classifySentiment(compound)
	emotions := e.detectEmotions(signal.Raw)
	dominantEmotion := "neutral"
	if len(emotions) > 0 {
		dominantEmotion = emotions[0].Label
	}

	urgencyScore := e.computeUrgency(signal.Raw, compound, emotions)
	urgencyStatus := "Normal"
	if urgencyScore >= e.urgencyConfig.UrgencyThreshold {
		urgencyStatus = "Critical"
	}

	sessionArousal := e.updateSessionArousal(signal.SessionID, urgencyScore)
	excitation, inhibition := e.BalanceSignals(math.Max(urgencyScore, sessionArousal))
	homeostasis := 1 - math.Abs(excitation-inhibition)
	if homeostasis < 0 {
		homeostasis = 0
	}

	output := e.composeRegulationSummary(ctx, signal.Raw, sentimentClass, dominantEmotion, urgencyStatus, homeostasis)
	confidence := 0.62 + (homeostasis * 0.25) + (sessionArousal * 0.1)
	if confidence > 0.99 {
		confidence = 0.99
	}

	return RegulationResult{
		Output:     output,
		Confidence: confidence,
		Analysis: RegulationAnalysis{
			SentimentConfig: e.sentimentConfig,
			EmotionConfig:   e.emotionConfig,
			UrgencyConfig:   e.urgencyConfig,
			SentimentClass:  sentimentClass,
			CompoundScore:   compound,
			EmotionScores:   emotions,
			DominantEmotion: dominantEmotion,
			UrgencyScore:    urgencyScore,
			UrgencyStatus:   urgencyStatus,
			SessionArousal:  sessionArousal,
			Excitation:      excitation,
			Inhibition:      inhibition,
			Homeostasis:     homeostasis,
		},
	}
}

func (e *RegulationEngine) computeCompoundScore(input string) float64 {
	positive := []string{"good", "great", "happy", "calm", "safe", "success", "love", "thanks"}
	negative := []string{"bad", "error", "angry", "sad", "fear", "urgent", "critical", "broken", "fail"}

	inputLower := strings.ToLower(input)
	score := 0.0
	for _, word := range positive {
		if strings.Contains(inputLower, word) {
			score += 0.18
		}
	}
	for _, word := range negative {
		if strings.Contains(inputLower, word) {
			score -= 0.2
		}
	}

	if score > 1 {
		score = 1
	}
	if score < -1 {
		score = -1
	}
	return score
}

func (e *RegulationEngine) classifySentiment(score float64) string {
	switch {
	case score <= -0.5:
		return "Very Negative"
	case score < -e.sentimentConfig.CompoundScoreThreshold:
		return "Negative"
	case score < e.sentimentConfig.CompoundScoreThreshold:
		return "Neutral"
	case score < 0.5:
		return "Positive"
	default:
		return "Very Positive"
	}
}

func (e *RegulationEngine) detectEmotions(input string) []EmotionScore {
	lexicon := map[string][]string{
		"joy":      {"happy", "great", "excited", "delighted", "success"},
		"fear":     {"fear", "worry", "risk", "unsafe", "anxious"},
		"anger":    {"angry", "furious", "annoyed", "frustrated", "rage"},
		"sadness":  {"sad", "upset", "lost", "disappointed", "depressed"},
		"disgust":  {"disgust", "gross", "hate", "awful"},
		"surprise": {"surprised", "unexpected", "suddenly", "shock"},
	}

	inputLower := strings.ToLower(input)
	scores := make([]EmotionScore, 0, len(lexicon))
	for label, words := range lexicon {
		intensity := 0.0
		for _, word := range words {
			if strings.Contains(inputLower, word) {
				intensity += 0.22
			}
		}
		if intensity > 1 {
			intensity = 1
		}
		if intensity > 0 {
			scores = append(scores, EmotionScore{Label: label, Intensity: intensity})
		}
	}

	sortEmotionScores(scores)
	return scores
}

func sortEmotionScores(scores []EmotionScore) {
	for i := 0; i < len(scores); i++ {
		for j := i + 1; j < len(scores); j++ {
			if scores[j].Intensity > scores[i].Intensity {
				scores[i], scores[j] = scores[j], scores[i]
			}
		}
	}
}

func (e *RegulationEngine) computeUrgency(input string, compound float64, emotions []EmotionScore) float64 {
	inputLower := strings.ToLower(input)
	lexicalSignals := []string{"urgent", "asap", "immediately", "critical", "now", "help", "failure"}
	contextualSignals := []string{"error", "broken", "risk", "down", "incident", "production"}

	lexicalScore := 0.0
	for _, word := range lexicalSignals {
		if strings.Contains(inputLower, word) {
			lexicalScore += 0.18
		}
	}

	contextualScore := 0.0
	for _, word := range contextualSignals {
		if strings.Contains(inputLower, word) {
			contextualScore += 0.16
		}
	}
	if len(emotions) > 0 && (emotions[0].Label == "fear" || emotions[0].Label == "anger") {
		contextualScore += emotions[0].Intensity * 0.2
	}
	if compound < -0.2 {
		contextualScore += math.Abs(compound) * 0.2
	}

	score := lexicalScore*e.urgencyConfig.LexicalWeight + contextualScore*e.urgencyConfig.ContextualWeight
	if score > 1 {
		score = 1
	}
	return score
}

func (e *RegulationEngine) updateSessionArousal(sessionID string, urgency float64) float64 {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	current := e.sessionArousal[sessionID]
	decayed := current * e.emotionConfig.DecayRate
	next := decayed + urgency*(1-e.emotionConfig.DecayRate)
	e.sessionArousal[sessionID] = next
	return next
}

func (e *RegulationEngine) composeRegulationSummary(ctx context.Context, input, sentimentClass, dominantEmotion, urgencyStatus string, homeostasis float64) string {
	fallback := fmt.Sprintf("Emotional state is %s with dominant emotion %s. Urgency is %s. Maintain homeostasis at %.2f with cautious response shaping.", sentimentClass, dominantEmotion, urgencyStatus, homeostasis)
	if e.gemini == nil {
		return fallback
	}

	prompt := fmt.Sprintf(`Act as Cortex D: Emotional Cortex.
Input: %s
Sentiment: %s
Dominant emotion: %s
Urgency status: %s
Homeostasis target: %.2f

Provide a concise emotional-regulatory strategy.`, input, sentimentClass, dominantEmotion, urgencyStatus, homeostasis)

	response, err := e.gemini.Ask(ctx, prompt)
	if err != nil || strings.TrimSpace(response) == "" {
		return fallback
	}
	return response
}

func (e *RegulationEngine) BalanceSignals(intensity float64) (float64, float64) {
	excitation := intensity
	inhibition := math.Min(1, intensity*0.8+0.1)
	return excitation, inhibition
}
