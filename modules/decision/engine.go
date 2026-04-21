package decision

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"brain/pkg/ml"
)

type DecisionSystem string

const (
	System1 DecisionSystem = "Intuitive"
	System2 DecisionSystem = "Rational"
)

type MCDMConfig struct {
	Method          string             `json:"method"`
	CriteriaWeights map[string]float64 `json:"criteria_weights"`
}

type RLConfig struct {
	Algorithm       string  `json:"algorithm"`
	DiscountFactor  float64 `json:"discount_factor"`
	ExplorationRate float64 `json:"exploration_rate"`
}

type PlanningConfig struct {
	PlanningHorizon     int     `json:"planning_horizon"`
	ConfidenceThreshold float64 `json:"confidence_threshold"`
}

type StrategyOption struct {
	Label string             `json:"label"`
	Score float64            `json:"score"`
	Notes map[string]float64 `json:"notes"`
}

type DecisionAnalysis struct {
	System             DecisionSystem   `json:"system"`
	MCDMConfig         MCDMConfig       `json:"mcdm_config"`
	RLConfig           RLConfig         `json:"rl_config"`
	PlanningConfig     PlanningConfig   `json:"planning_config"`
	IntentProfile      map[string]bool  `json:"intent_profile"`
	Options            []StrategyOption `json:"options"`
	Selected           StrategyOption   `json:"selected"`
	RiskScore          float64          `json:"risk_score"`
	UrgencyScore       float64          `json:"urgency_score"`
	EvidenceScore      float64          `json:"evidence_score"`
	UncertaintyScore   float64          `json:"uncertainty_score"`
	ReversibilityScore float64          `json:"reversibility_score"`
	Escalate           bool             `json:"escalate"`
	Guardrail          string           `json:"guardrail"`
	RecommendedAction  string           `json:"recommended_action"`
}

type DecisionResult struct {
	Output     string
	Confidence float64
	Analysis   DecisionAnalysis
}

type DecisionEngine struct {
	gemini         *ml.GeminiClient
	mcdmConfig     MCDMConfig
	rlConfig       RLConfig
	planningConfig PlanningConfig
}

func NewDecisionEngine(gemini *ml.GeminiClient) *DecisionEngine {
	return &DecisionEngine{
		gemini: gemini,
		mcdmConfig: MCDMConfig{
			Method: "TOPSIS-style",
			CriteriaWeights: map[string]float64{
				"logic":   0.40,
				"memory":  0.25,
				"emotion": 0.05,
				"pattern": 0.15,
				"risk":    0.15,
			},
		},
		rlConfig: RLConfig{
			Algorithm:       "PPO-style",
			DiscountFactor:  0.97,
			ExplorationRate: 0.10,
		},
		planningConfig: PlanningConfig{
			PlanningHorizon:     5,
			ConfidenceThreshold: 0.75,
		},
	}
}

func (e *DecisionEngine) MakeDecision(ctx context.Context, input string) DecisionResult {
	profile := e.buildIntentProfile(input)
	system := e.evaluateSystem(input, profile)
	options := e.scoreOptions(input, profile)
	sort.Slice(options, func(i, j int) bool { return options[i].Score > options[j].Score })
	selected := options[0]
	riskScore := e.assessRisk(input)
	urgencyScore := e.assessUrgency(input, profile)
	evidenceScore := e.assessEvidence(input, profile)
	uncertaintyScore := e.assessUncertainty(input, profile)
	reversibilityScore := e.assessReversibility(input, profile)
	selected, guardrail, escalate := e.applyGuardrails(options, selected, riskScore, urgencyScore, evidenceScore, uncertaintyScore, reversibilityScore)

	confidence := selected.Score*(1-e.rlConfig.ExplorationRate*0.25) + (e.rlConfig.DiscountFactor * 0.08)
	confidence += evidenceScore * 0.08
	confidence += reversibilityScore * 0.04
	confidence -= uncertaintyScore * 0.10
	if escalate {
		confidence -= 0.12
	}
	if confidence > 0.99 {
		confidence = 0.99
	}
	if confidence < 0.25 {
		confidence = 0.25
	}

	action := e.recommendedAction(selected, escalate)
	output := e.composeDecisionOutput(ctx, input, system, selected, confidence, riskScore, escalate, action)
	return DecisionResult{
		Output:     output,
		Confidence: confidence,
		Analysis: DecisionAnalysis{
			System:             system,
			MCDMConfig:         e.mcdmConfig,
			RLConfig:           e.rlConfig,
			PlanningConfig:     e.planningConfig,
			IntentProfile:      profile,
			Options:            options,
			Selected:           selected,
			RiskScore:          riskScore,
			UrgencyScore:       urgencyScore,
			EvidenceScore:      evidenceScore,
			UncertaintyScore:   uncertaintyScore,
			ReversibilityScore: reversibilityScore,
			Escalate:           escalate,
			Guardrail:          guardrail,
			RecommendedAction:  action,
		},
	}
}

func (e *DecisionEngine) evaluateSystem(input string, profile map[string]bool) DecisionSystem {
	inputLower := strings.ToLower(input)
	if len(input) < 80 || profile["urgent"] || profile["execution"] || containsDecisionSignal(inputLower, "urgent", "asap", "critical", "choose now") {
		return System1
	}
	return System2
}

func (e *DecisionEngine) scoreOptions(input string, profile map[string]bool) []StrategyOption {
	inputLower := strings.ToLower(input)
	riskSignal := scorePresence(inputLower, "risk", "critical", "failure", "security", "urgent")
	unknownSignal := scorePresence(inputLower, "unknown", "maybe", "unclear", "analyze", "investigate")
	actionSignal := scorePresence(inputLower, "implement", "fix", "build", "create", "execute")
	evidenceSignal := e.assessEvidence(input, profile)
	reversibilitySignal := e.assessReversibility(input, profile)

	options := []StrategyOption{
		{
			Label: "conservative",
			Notes: map[string]float64{
				"logic":   0.82,
				"memory":  0.74 + evidenceSignal*0.08,
				"emotion": 0.55 + riskSignal*0.2,
				"pattern": 0.65,
				"risk":    0.90 - actionSignal*0.1 + reversibilitySignal*0.06,
			},
		},
		{
			Label: "balanced",
			Notes: map[string]float64{
				"logic":   0.88,
				"memory":  0.78 + evidenceSignal*0.06,
				"emotion": 0.52,
				"pattern": 0.76 + boolBonus(profile["analysis"], 0.05),
				"risk":    0.72 + reversibilitySignal*0.04,
			},
		},
		{
			Label: "exploratory",
			Notes: map[string]float64{
				"logic":   0.70 + actionSignal*0.12,
				"memory":  0.60,
				"emotion": 0.42,
				"pattern": 0.80 + unknownSignal*0.08 + boolBonus(profile["research"], 0.05),
				"risk":    0.48 + reversibilitySignal*0.08,
			},
		},
	}

	for i := range options {
		options[i].Score = e.weightedScore(options[i].Notes)
	}
	return options
}

func (e *DecisionEngine) weightedScore(criteria map[string]float64) float64 {
	total := 0.0
	weightSum := 0.0
	for key, weight := range e.mcdmConfig.CriteriaWeights {
		total += criteria[key] * weight
		weightSum += weight
	}
	if weightSum == 0 {
		return 0
	}
	return total / weightSum
}

func (e *DecisionEngine) composeDecisionOutput(ctx context.Context, input string, system DecisionSystem, selected StrategyOption, confidence float64, riskScore float64, escalate bool, action string) string {
	profile := e.buildIntentProfile(input)
	urgencyScore := e.assessUrgency(input, profile)
	evidenceScore := e.assessEvidence(input, profile)
	uncertaintyScore := e.assessUncertainty(input, profile)
	reversibilityScore := e.assessReversibility(input, profile)
	fallback := fmt.Sprintf("[%s Mode]\nStrategy: %s\nConfidence: %.2f\nRisk: %.2f\nUrgency: %.2f\nEvidence: %.2f\nUncertainty: %.2f\nReversibility: %.2f\nEscalate: %t\nRecommended action: %s", system, selected.Label, confidence, riskScore, urgencyScore, evidenceScore, uncertaintyScore, reversibilityScore, escalate, action)
	if e.gemini == nil {
		return fallback
	}

	prompt := fmt.Sprintf(`Act as Cortex F: Decision Maker.
Input: %s
System: %s
MCDM method: %s
RL algorithm: %s gamma=%.2f epsilon=%.2f
Planning horizon: %d
Selected strategy: %s
Confidence: %.2f
Risk score: %.2f
Urgency score: %.2f
Evidence score: %.2f
Uncertainty score: %.2f
Reversibility score: %.2f
Escalation required: %t
Recommended action: %s

Return a concise strategic decision summary with one explicit next action.`, input, system, e.mcdmConfig.Method, e.rlConfig.Algorithm, e.rlConfig.DiscountFactor, e.rlConfig.ExplorationRate, e.planningConfig.PlanningHorizon, selected.Label, confidence, riskScore, urgencyScore, evidenceScore, uncertaintyScore, reversibilityScore, escalate, action)

	response, err := e.gemini.Ask(ctx, prompt)
	if err != nil || strings.TrimSpace(response) == "" {
		return fallback
	}
	return fmt.Sprintf("[%s Mode] %s", system, response)
}

func (e *DecisionEngine) assessRisk(input string) float64 {
	inputLower := strings.ToLower(input)
	return clampRisk(0.25 + scorePresence(inputLower, "risk", "critical", "security", "failure", "urgent", "breach", "incident") + scorePresence(inputLower, "unknown", "unclear", "investigate")*0.4)
}

func (e *DecisionEngine) applyGuardrails(options []StrategyOption, selected StrategyOption, riskScore, urgencyScore, evidenceScore, uncertaintyScore, reversibilityScore float64) (StrategyOption, string, bool) {
	escalate := riskScore >= 0.72 || urgencyScore >= 0.74
	guardrail := "standard"

	if riskScore >= 0.85 {
		if conservative, ok := findOption(options, "conservative"); ok {
			selected = conservative
		}
		guardrail = "critical-risk-forced-conservative"
		return selected, guardrail, true
	}

	if uncertaintyScore >= 0.70 && evidenceScore < 0.45 {
		if conservative, ok := findOption(options, "conservative"); ok {
			selected = conservative
		}
		guardrail = "high-uncertainty-low-evidence"
		return selected, guardrail, true
	}

	if selected.Score < e.planningConfig.ConfidenceThreshold {
		if balanced, ok := findOption(options, "balanced"); ok {
			selected = balanced
		}
		guardrail = "low-confidence-balanced-fallback"
		escalate = true
	}

	if reversibilityScore < 0.30 && selected.Label == "exploratory" {
		if balanced, ok := findOption(options, "balanced"); ok {
			selected = balanced
		}
		guardrail = "irreversible-action-blocked-exploration"
		escalate = true
	}

	if riskScore >= 0.72 && selected.Label == "exploratory" {
		if balanced, ok := findOption(options, "balanced"); ok {
			selected = balanced
		}
		guardrail = "high-risk-blocked-exploration"
	}

	return selected, guardrail, escalate
}

func (e *DecisionEngine) buildIntentProfile(input string) map[string]bool {
	inputLower := strings.ToLower(input)
	return map[string]bool{
		"urgent":    containsDecisionSignal(inputLower, "urgent", "critical", "asap", "immediately", "now"),
		"analysis":  containsDecisionSignal(inputLower, "analyze", "reason", "why", "compare", "assess"),
		"execution": containsDecisionSignal(inputLower, "implement", "execute", "fix", "build", "deploy"),
		"research":  containsDecisionSignal(inputLower, "investigate", "explore", "experiment", "discover"),
		"safety":    containsDecisionSignal(inputLower, "security", "policy", "legal", "privacy", "compliance"),
	}
}

func (e *DecisionEngine) assessUrgency(input string, profile map[string]bool) float64 {
	score := scorePresence(strings.ToLower(input), "urgent", "asap", "critical", "immediately", "deadline", "now")
	score += boolBonus(profile["urgent"], 0.18)
	return clampRisk(score)
}

func (e *DecisionEngine) assessEvidence(input string, profile map[string]bool) float64 {
	score := 0.22
	score += scorePresence(strings.ToLower(input), "because", "evidence", "history", "report", "data", "result") * 0.6
	score += boolBonus(profile["analysis"], 0.14)
	if len(strings.Fields(input)) > 18 {
		score += 0.12
	}
	return clampRisk(score)
}

func (e *DecisionEngine) assessUncertainty(input string, profile map[string]bool) float64 {
	score := scorePresence(strings.ToLower(input), "maybe", "perhaps", "unclear", "unknown", "possible", "guess") * 0.8
	score += boolBonus(profile["research"], 0.10)
	return clampRisk(score)
}

func (e *DecisionEngine) assessReversibility(input string, profile map[string]bool) float64 {
	score := 0.30
	score += scorePresence(strings.ToLower(input), "test", "pilot", "draft", "review", "simulate", "safe") * 0.5
	score += boolBonus(profile["analysis"], 0.08)
	score -= boolBonus(profile["execution"], 0.05)
	return clampRisk(score)
}

func (e *DecisionEngine) recommendedAction(selected StrategyOption, escalate bool) string {
	if escalate {
		return "take a reversible step and request human review"
	}

	switch selected.Label {
	case "conservative":
		return "stabilize the situation and gather more evidence"
	case "balanced":
		return "execute the safest useful next step and monitor feedback"
	default:
		return "run a controlled experiment with rollback available"
	}
}

func findOption(options []StrategyOption, label string) (StrategyOption, bool) {
	for _, option := range options {
		if option.Label == label {
			return option, true
		}
	}
	return StrategyOption{}, false
}

func clampRisk(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func containsDecisionSignal(input string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(input, word) {
			return true
		}
	}
	return false
}

func scorePresence(input string, words ...string) float64 {
	score := 0.0
	for _, word := range words {
		if strings.Contains(input, word) {
			score += 0.15
		}
	}
	if score > 1 {
		score = 1
	}
	return score
}

func boolBonus(enabled bool, value float64) float64 {
	if enabled {
		return value
	}
	return 0
}
