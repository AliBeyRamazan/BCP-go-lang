package core

import (
	"fmt"
	"math"
	"reflect"
	"strings"

	"brain/pkg/types"
)

func augmentDecisionWithCrossModuleSignals(results map[types.ModuleID]types.ModuleResult) {
	decisionResult, ok := results[types.Decision]
	if !ok || decisionResult.Metadata == nil {
		return
	}

	thinking := results[types.Thinking]
	memory := results[types.Memory]
	regulation := results[types.Regulation]

	thinkingScore := confidenceOrZero(thinking)
	memoryScore := confidenceOrZero(memory)
	regulationScore := confidenceOrZero(regulation)
	regulationRisk := regulationRiskScore(regulation)
	thinkingConsistency := extractFloat(thinking.Metadata, "self_consistency_score")
	memoryEvidence := extractMemoryEvidence(memory)
	patternConfidence := confidenceOrZero(results[types.Pattern])
	homeostasis := extractFloat(regulation.Metadata, "homeostasis_level")

	compositeSupport := thinkingScore*0.30 + memoryScore*0.22 + regulationScore*0.18 + thinkingConsistency*0.12 + memoryEvidence*0.10 + patternConfidence*0.08
	riskAdjustedConfidence := clamp01(decisionResult.Confidence*0.55 + compositeSupport*0.45 - regulationRisk*0.18 + homeostasis*0.05)
	alignment := "aligned"
	if regulationRisk >= 0.72 {
		alignment = "guarded"
	}
	if thinkingScore < 0.45 || memoryScore < 0.35 {
		alignment = "weak_support"
	}
	if math.Abs(thinkingScore-memoryScore) > 0.30 || math.Abs(regulationScore-thinkingScore) > 0.35 {
		alignment = "divergent"
	}

	decisionResult.Confidence = riskAdjustedConfidence
	decisionResult.Metadata["cross_module_scores"] = map[string]float64{
		"thinking_support":     thinkingScore,
		"memory_support":       memoryScore,
		"regulation_support":   regulationScore,
		"regulation_risk":      regulationRisk,
		"composite_support":    compositeSupport,
		"thinking_consistency": thinkingConsistency,
		"memory_evidence":      memoryEvidence,
		"pattern_support":      patternConfidence,
		"homeostasis":          homeostasis,
	}
	decisionResult.Metadata["cross_module_alignment"] = alignment
	decisionResult.Metadata["risk_adjusted_confidence"] = riskAdjustedConfidence
	decisionResult.Metadata["supporting_modules"] = []string{"thinking", "memory", "regulation", "pattern"}

	decisionResult.Output = strings.TrimSpace(decisionResult.Output) + "\n\nCross-Module Decision Review:\n" +
		fmt.Sprintf("- Thinking support: %.2f\n- Thinking consistency: %.2f\n- Memory support: %.2f\n- Memory evidence: %.2f\n- Pattern support: %.2f\n- Regulation support: %.2f\n- Regulation risk: %.2f\n- Homeostasis: %.2f\n- Composite support: %.2f\n- Alignment: %s",
			thinkingScore, thinkingConsistency, memoryScore, memoryEvidence, patternConfidence, regulationScore, regulationRisk, homeostasis, compositeSupport, alignment)

	results[types.Decision] = decisionResult
}

func confidenceOrZero(result types.ModuleResult) float64 {
	if result.Done && result.Error == nil {
		return result.Confidence
	}
	return 0
}

func regulationRiskScore(result types.ModuleResult) float64 {
	if result.Metadata == nil {
		return 0
	}
	if urgency, ok := result.Metadata["urgency_score"].(float64); ok {
		return clamp01(urgency)
	}
	if status, ok := result.Metadata["urgency_status"].(string); ok && strings.EqualFold(status, "Critical") {
		return 0.85
	}
	return 0
}

func extractFloat(metadata map[string]interface{}, key string) float64 {
	if metadata == nil {
		return 0
	}
	if value, ok := metadata[key].(float64); ok {
		return clamp01(value)
	}
	return 0
}

func extractMemoryEvidence(result types.ModuleResult) float64 {
	if result.Metadata == nil {
		return 0
	}
	chunks, ok := result.Metadata["retrieved_chunks"]
	if !ok {
		return 0
	}
	value := reflect.ValueOf(chunks)
	if value.Kind() == reflect.Slice || value.Kind() == reflect.Array {
		return clamp01(float64(value.Len()) * 0.18)
	}
	return 0
}

func clamp01(value float64) float64 {
	if value < 0.05 {
		return 0.05
	}
	if value > 0.99 {
		return 0.99
	}
	return value
}
