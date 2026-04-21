package core

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"brain/pkg/types"
)

func buildInitialFusionReport(signal types.Signal, sections []string, notes []string, confidence float64, plan []types.PlanStep) string {
	report := make([]string, 0, 6)
	report = append(report, "Central Fusion - Initial Synthesis Report")
	report = append(report, fmt.Sprintf("Input Summary:\n- Session: %s\n- Tenant: %s\n- Confidence: %.2f", safeValue(signal.SessionID, "default"), safeValue(signal.TenantID, "default"), confidence))
	report = append(report, "Cross-Cortex Findings:\n"+joinSections(sections))
	if len(notes) > 0 {
		report = append(report, "Warnings and Signals:\n- "+strings.Join(notes, "\n- "))
	}
	if len(plan) > 0 {
		planLines := make([]string, 0, len(plan))
		for _, step := range plan {
			planLines = append(planLines, fmt.Sprintf("- Step %d: %s", step.Index, step.Description))
		}
		report = append(report, "Draft Action Plan:\n"+strings.Join(planLines, "\n"))
	}
	return strings.Join(report, "\n\n")
}

func buildDetailedCentralReport(signal types.Signal, results map[types.ModuleID]types.ModuleResult, initial string, conflictPolicy string, final string) string {
	moduleIDs := make([]string, 0, len(results))
	for id := range results {
		moduleIDs = append(moduleIDs, string(id))
	}
	sort.Strings(moduleIDs)

	moduleBlocks := make([]string, 0, len(moduleIDs))
	for _, rawID := range moduleIDs {
		id := types.ModuleID(rawID)
		result := results[id]
		moduleBlocks = append(moduleBlocks, fmt.Sprintf("%s:\n%s", strings.ToUpper(rawID), strings.TrimSpace(result.Output)))
	}

	report := []string{
		"Central Meta-Brain Final Report",
		fmt.Sprintf("Executive Context:\n- Signal ID: %s\n- Session: %s\n- Tenant: %s\n- Conflict policy: %s", signal.ID, safeValue(signal.SessionID, "default"), safeValue(signal.TenantID, "default"), conflictPolicy),
		"Initial Fusion View:\n" + strings.TrimSpace(initial),
		"Consensus Overview:\n" + buildConsensusOverview(results),
		"Confidence Matrix:\n" + buildConfidenceMatrix(results),
		"Risk Matrix:\n" + buildRiskMatrix(results),
		"Evidence Map:\n" + buildEvidenceMap(results),
		"Per-Module Specialist Reports:\n" + strings.Join(moduleBlocks, "\n\n"),
		"Final Consolidated Assessment:\n" + strings.TrimSpace(final),
		"Decision Guidance:\n- Use the consolidated assessment as the primary answer.\n- Use specialist reports as supporting evidence.\n- If regulation or decision signals high risk, favor reversible next steps.",
	}
	return strings.Join(report, "\n\n")
}

func buildConsensusOverview(results map[types.ModuleID]types.ModuleResult) string {
	if len(results) == 0 {
		return "- No consensus data available."
	}
	score := consensusScore(results)
	return fmt.Sprintf("- Consensus score: %.2f\n- Agreement band: %s\n- Disagreement map: %s", score, confidenceBand(score), buildDisagreementMap(results))
}

func joinSections(sections []string) string {
	clean := make([]string, 0, len(sections))
	for _, section := range sections {
		section = strings.TrimSpace(section)
		if section != "" {
			clean = append(clean, section)
		}
	}
	if len(clean) == 0 {
		return "- No successful specialist findings were available."
	}
	return strings.Join(clean, "\n\n")
}

func safeValue(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func buildConfidenceMatrix(results map[types.ModuleID]types.ModuleResult) string {
	moduleIDs := sortedModuleIDs(results)
	lines := make([]string, 0, len(moduleIDs))
	for _, id := range moduleIDs {
		result := results[id]
		lines = append(lines, fmt.Sprintf("- %s: confidence=%.2f status=%s", id, result.Confidence, confidenceBand(result.Confidence)))
	}
	if len(lines) == 0 {
		return "- No confidence data available."
	}
	return strings.Join(lines, "\n")
}

func buildRiskMatrix(results map[types.ModuleID]types.ModuleResult) string {
	moduleIDs := sortedModuleIDs(results)
	lines := make([]string, 0, len(moduleIDs))
	for _, id := range moduleIDs {
		lines = append(lines, fmt.Sprintf("- %s: risk=%s", id, moduleRiskLabel(id, results[id])))
	}
	if len(lines) == 0 {
		return "- No risk data available."
	}
	return strings.Join(lines, "\n")
}

func buildEvidenceMap(results map[types.ModuleID]types.ModuleResult) string {
	moduleIDs := sortedModuleIDs(results)
	lines := make([]string, 0, len(moduleIDs))
	for _, id := range moduleIDs {
		lines = append(lines, fmt.Sprintf("- %s: %s", id, moduleEvidence(results[id])))
	}
	if len(lines) == 0 {
		return "- No evidence map available."
	}
	return strings.Join(lines, "\n")
}

func sortedModuleIDs(results map[types.ModuleID]types.ModuleResult) []types.ModuleID {
	moduleIDs := make([]types.ModuleID, 0, len(results))
	for id := range results {
		moduleIDs = append(moduleIDs, id)
	}
	sort.Slice(moduleIDs, func(i, j int) bool { return moduleIDs[i] < moduleIDs[j] })
	return moduleIDs
}

func moduleRiskLabel(id types.ModuleID, result types.ModuleResult) string {
	if result.Error != nil {
		return "high(error)"
	}
	if result.Metadata == nil {
		return "low"
	}

	switch id {
	case types.Regulation:
		if status, ok := result.Metadata["urgency_status"].(string); ok && status == "Critical" {
			return "high"
		}
	case types.Decision:
		if escalate, ok := result.Metadata["escalation_required"].(bool); ok && escalate {
			return "high"
		}
	case types.Sensory:
		if noisy, ok := result.Metadata["noise_detected"].(bool); ok && noisy {
			return "medium"
		}
	case types.Thinking:
		if score, ok := result.Metadata["self_consistency_score"].(float64); ok && score < 0.65 {
			return "medium"
		}
	case types.Memory:
		if hasNoRetrievedChunks(result.Metadata) {
			return "medium"
		}
	}

	if result.Confidence < 0.45 {
		return "medium"
	}
	return "low"
}

func moduleEvidence(result types.ModuleResult) string {
	if result.Metadata != nil {
		if chunks, ok := result.Metadata["retrieved_chunks"]; ok && !isEmptyCollection(chunks) {
			return "retrieved contextual memory chunks available"
		}
		if intents, ok := result.Metadata["intents"]; ok && !isEmptyCollection(intents) {
			return "intent and pattern matches available"
		}
	}
	if strings.TrimSpace(result.Output) == "" {
		return "no evidence available"
	}
	output := strings.TrimSpace(result.Output)
	if len(output) > 180 {
		output = output[:180] + "..."
	}
	return output
}

func hasNoRetrievedChunks(metadata map[string]interface{}) bool {
	if metadata == nil {
		return true
	}
	chunks, ok := metadata["retrieved_chunks"]
	if !ok {
		return true
	}
	return isEmptyCollection(chunks)
}

func isEmptyCollection(value interface{}) bool {
	if value == nil {
		return true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map, reflect.String:
		return rv.Len() == 0
	default:
		return false
	}
}

func consensusScore(results map[types.ModuleID]types.ModuleResult) float64 {
	if len(results) == 0 {
		return 0
	}
	total := 0.0
	count := 0.0
	for _, result := range results {
		if result.Error == nil {
			total += result.Confidence
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return total / count
}

func buildDisagreementMap(results map[types.ModuleID]types.ModuleResult) string {
	moduleIDs := sortedModuleIDs(results)
	pairs := make([]string, 0)
	for i := 0; i < len(moduleIDs); i++ {
		for j := i + 1; j < len(moduleIDs); j++ {
			a := results[moduleIDs[i]]
			b := results[moduleIDs[j]]
			delta := a.Confidence - b.Confidence
			if delta < 0 {
				delta = -delta
			}
			if delta >= 0.22 {
				pairs = append(pairs, fmt.Sprintf("%s/%s=%.2f", moduleIDs[i], moduleIDs[j], delta))
			}
		}
	}
	if len(pairs) == 0 {
		return "low divergence"
	}
	return strings.Join(pairs, ", ")
}

func confidenceBand(value float64) string {
	switch {
	case value >= 0.85:
		return "high"
	case value >= 0.65:
		return "medium"
	default:
		return "low"
	}
}
