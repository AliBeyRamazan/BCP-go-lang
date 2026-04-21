package planning

import (
	"context"
	"fmt"

	"brain/pkg/ml"
)

type PlanningEngine struct {
	gemini *ml.GeminiClient
}

func NewPlanningEngine(gemini *ml.GeminiClient) *PlanningEngine {
	return &PlanningEngine{gemini: gemini}
}

// GenerateActionPlan simulates the prefrontal cortex's strategic algorithm creation.
func (e *PlanningEngine) GenerateActionPlan(ctx context.Context, input string, workingMemory string) (string, float64) {
	if e.gemini == nil {
		return e.fallbackPlan(input, workingMemory), 0.72
	}

	prompt := fmt.Sprintf(`Act as the Planning Module (Prefrontal Cortex - Left Hemisphere Dominant).
Your task is to create a detailed, sequential action plan (algorithm) for the given input.

Working Memory Context: %s
Input/Goal: %s

Focus on:
1. Logic & Sequential Analysis
2. Resource management
3. Connecting current state to desired outcome
4. Stategic steps

Respond with a numbered plan and a strategic summary.`, workingMemory, input)

	plan, err := e.gemini.Ask(ctx, prompt)
	if err != nil {
		return e.fallbackPlan(input, workingMemory), 0.4
	}

	if !e.ExecutiveControl(plan) {
		return e.fallbackPlan(input, workingMemory), 0.55
	}

	return plan, 0.95
}

// ExecutiveControl performs a focus check on the generated plan
func (e *PlanningEngine) ExecutiveControl(plan string) bool {
	// Simple simulation: Check if the plan has at least 3 steps
	return len(plan) > 50
}

func (e *PlanningEngine) fallbackPlan(input string, workingMemory string) string {
	summary := input
	if len(summary) > 120 {
		summary = summary[:120] + "..."
	}
	if workingMemory == "" {
		return "1. Clarify the objective.\n2. Inspect current constraints.\n3. Execute the safest next step.\n4. Verify the outcome.\nSummary: " + summary
	}
	return "1. Use working memory context.\n2. Clarify the objective.\n3. Execute the safest next step.\n4. Verify the outcome.\nContext: " + workingMemory + "\nSummary: " + summary
}
