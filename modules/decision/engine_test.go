package decision

import (
	"context"
	"testing"

	"brain/pkg/ml"
)

func TestMakeDecisionSelectsStrategy(t *testing.T) {
	engine := NewDecisionEngine(ml.NewGeminiClient(""))
	result := engine.MakeDecision(context.Background(), "fix the critical error with the safest strategy")

	if result.Analysis.Selected.Label == "" {
		t.Fatal("expected selected strategy")
	}
	if len(result.Analysis.Options) == 0 {
		t.Fatal("expected scored options")
	}
}

func TestMakeDecisionAppliesRiskGuardrails(t *testing.T) {
	engine := NewDecisionEngine(ml.NewGeminiClient(""))
	result := engine.MakeDecision(context.Background(), "critical security incident unknown failure urgent investigate immediately")

	if result.Analysis.RiskScore < 0.72 {
		t.Fatalf("expected elevated risk score, got %f", result.Analysis.RiskScore)
	}
	if !result.Analysis.Escalate {
		t.Fatal("expected escalation for critical risk")
	}
	if result.Analysis.Guardrail == "" {
		t.Fatal("expected guardrail reason")
	}
	if result.Analysis.RecommendedAction == "" {
		t.Fatal("expected recommended action")
	}
}

func TestMakeDecisionEscalatesOnHighUncertaintyLowEvidence(t *testing.T) {
	engine := NewDecisionEngine(ml.NewGeminiClient(""))
	result := engine.MakeDecision(context.Background(), "maybe perhaps unknown unclear possible guess what should we do")

	if result.Analysis.UncertaintyScore < 0.70 {
		t.Fatalf("expected high uncertainty score, got %f", result.Analysis.UncertaintyScore)
	}
	if result.Analysis.EvidenceScore >= 0.45 {
		t.Fatalf("expected low evidence score, got %f", result.Analysis.EvidenceScore)
	}
	if !result.Analysis.Escalate {
		t.Fatal("expected escalation for uncertain low-evidence decision")
	}
	if result.Analysis.Guardrail == "" {
		t.Fatal("expected guardrail reason")
	}
}
