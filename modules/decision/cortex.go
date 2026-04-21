package decision

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"brain/pkg/cortex"
	"brain/pkg/ml"
	"brain/pkg/types"
)

type DecisionCortex struct {
	*cortex.BaseCortex
	memory *LocalMemory
	logic  *LocalLogic
}

func NewDecisionCortex(baseDir string, gemini *ml.GeminiClient, logger *slog.Logger) *DecisionCortex {
	base, _ := cortex.NewBaseCortex(types.Decision, baseDir, logger)
	return &DecisionCortex{
		BaseCortex: base,
		memory:     NewLocalMemory(base),
		logic:      NewLocalLogic(gemini),
	}
}

func (c *DecisionCortex) ID() types.ModuleID { return types.Decision }

func (c *DecisionCortex) Process(ctx context.Context, signal types.Signal) types.ModuleResult {
	start := time.Now()
	signal, contractMeta := cortex.SanitizeSignal(signal, c.ID())

	decisionResult := c.logic.BrainDecisionCycle(ctx, signal.Raw)
	detailedOutput := cortex.BuildSpecialistReport(
		"Cortex F - Decision Engine Report",
		decisionResult.Output,
		[]string{
			"Selected strategy: " + decisionResult.Analysis.Selected.Label,
			"Decision system: " + string(decisionResult.Analysis.System),
			"Risk score: " + fmt.Sprintf("%.2f", decisionResult.Analysis.RiskScore),
			"Urgency score: " + fmt.Sprintf("%.2f", decisionResult.Analysis.UrgencyScore),
			"Evidence score: " + fmt.Sprintf("%.2f", decisionResult.Analysis.EvidenceScore),
			"Uncertainty score: " + fmt.Sprintf("%.2f", decisionResult.Analysis.UncertaintyScore),
		},
		cortex.CollectConditional(
			cortex.ConditionalItem{Condition: decisionResult.Analysis.Escalate, Message: "Escalation is required before any irreversible action."},
			cortex.ConditionalItem{Condition: decisionResult.Analysis.Selected.Score < decisionResult.Analysis.PlanningConfig.ConfidenceThreshold, Message: "Selected strategy remains below preferred confidence threshold."},
		),
		[]string{
			decisionResult.Analysis.RecommendedAction,
			"Use planning output to convert the selected strategy into controlled execution steps.",
		},
	)
	metadata := map[string]interface{}{
		"brain_decision_system": "enabled",
		"decision_system":       decisionResult.Analysis.System,
		"mcdm_config":           decisionResult.Analysis.MCDMConfig,
		"rl_config":             decisionResult.Analysis.RLConfig,
		"planning_config":       decisionResult.Analysis.PlanningConfig,
		"strategy_options":      decisionResult.Analysis.Options,
		"selected_strategy":     decisionResult.Analysis.Selected,
		"risk_score":            decisionResult.Analysis.RiskScore,
		"urgency_score":         decisionResult.Analysis.UrgencyScore,
		"evidence_score":        decisionResult.Analysis.EvidenceScore,
		"uncertainty_score":     decisionResult.Analysis.UncertaintyScore,
		"reversibility_score":   decisionResult.Analysis.ReversibilityScore,
		"intent_profile":        decisionResult.Analysis.IntentProfile,
		"escalation_required":   decisionResult.Analysis.Escalate,
		"guardrail":             decisionResult.Analysis.Guardrail,
		"recommended_action":    decisionResult.Analysis.RecommendedAction,
	}
	for key, value := range contractMeta {
		metadata[key] = value
	}

	if err := c.memory.Store(signal.ID, []byte(detailedOutput)); err != nil {
		c.MarkFailure(err)
		metadata["storage_error"] = err.Error()
		return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, decisionResult.Confidence, metadata, err)
	}

	c.MarkHealthy()
	return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, decisionResult.Confidence, metadata, nil)
}

func (c *DecisionCortex) Health() bool { return c.BaseCortex.Health() }
func (c *DecisionCortex) Reset()       { c.BaseCortex.ResetState() }
