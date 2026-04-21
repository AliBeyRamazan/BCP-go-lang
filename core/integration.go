package core

import (
	"context"
	"fmt"
	"strings"
	"time"

	"brain/pkg/types"
)

type FusionConfig struct {
	Weights        map[types.ModuleID]float64
	LatencyBudget  time.Duration
	ConflictPolicy string
}

type Integrator struct {
	config FusionConfig
	meta   *MetaBrain
}

func NewIntegrator() *Integrator {
	return NewIntegratorWithMeta(nil)
}

func NewIntegratorWithMeta(meta *MetaBrain) *Integrator {
	return &Integrator{
		config: FusionConfig{
			Weights: map[types.ModuleID]float64{
				types.Pattern:    0.18,
				types.Thinking:   0.28,
				types.Memory:     0.20,
				types.Decision:   0.17,
				types.Planning:   0.07,
				types.Sensory:    0.05,
				types.Regulation: 0.05,
			},
			LatencyBudget:  200 * time.Millisecond,
			ConflictPolicy: "logic_priority_unless_urgency_is_critical",
		},
		meta: meta,
	}
}

func (i *Integrator) Fuse(ctx context.Context, signal types.Signal, results map[types.ModuleID]types.ModuleResult) (types.FusionResult, error) {
	start := time.Now()
	augmentDecisionWithCrossModuleSignals(results)

	orderedIDs := []types.ModuleID{
		types.Pattern,
		types.Thinking,
		types.Memory,
		types.Decision,
		types.Planning,
		types.Sensory,
		types.Regulation,
	}
	labels := map[types.ModuleID]string{
		types.Pattern:    "Pattern",
		types.Thinking:   "Thinking",
		types.Memory:     "Memory",
		types.Decision:   "Decision",
		types.Planning:   "Planning",
		types.Sensory:    "Sensory",
		types.Regulation: "Regulation",
	}
	weights := i.effectiveWeights(results)

	var sections []string
	var notes []string
	var totalConfidence float64
	var weightSum float64
	seenOutputs := make(map[string]struct{})

	for _, id := range orderedIDs {
		res, ok := results[id]
		if !ok {
			continue
		}
		if res.Error != nil {
			notes = append(notes, fmt.Sprintf("%s error: %v", id, res.Error))
			continue
		}
		if res.Latency > i.config.LatencyBudget {
			notes = append(notes, fmt.Sprintf("%s exceeded latency budget: %s > %s", id, res.Latency, i.config.LatencyBudget))
		}

		output := strings.TrimSpace(res.Output)
		if output == "" {
			notes = append(notes, fmt.Sprintf("%s returned an empty output", id))
			continue
		}

		weight := weights[id]
		totalConfidence += res.Confidence * weight
		weightSum += weight

		if _, exists := seenOutputs[output]; exists {
			continue
		}
		seenOutputs[output] = struct{}{}

		if len(results) == 1 {
			sections = append(sections, output)
			continue
		}

		sections = append(sections, fmt.Sprintf("%s:\n%s", labels[id], output))
	}

	if len(notes) > 0 {
		sections = append(sections, "System Notes:\n- "+strings.Join(notes, "\n- "))
	}

	finalConfidence := 0.0
	if weightSum > 0 {
		finalConfidence = totalConfidence / weightSum
	}

	var plan []types.PlanStep
	if planningResult, ok := results[types.Planning]; ok && planningResult.Error == nil {
		plan = extractPlanSteps(planningResult.Output)
	}

	initialSynthesis := buildInitialFusionReport(signal, sections, notes, finalConfidence, plan)

	response := initialSynthesis
	metaSynthesis := ""
	if i.meta != nil && len(results) > 1 {
		secondPass, err := i.meta.SecondPass(ctx, signal, results, initialSynthesis, i.config.ConflictPolicy)
		if err == nil && strings.TrimSpace(secondPass) != "" {
			metaSynthesis = secondPass
			response = buildDetailedCentralReport(signal, results, initialSynthesis, i.config.ConflictPolicy, secondPass)
		}
	}

	return types.FusionResult{
		SignalID:         signal.ID,
		SessionID:        signal.SessionID,
		TenantID:         signal.TenantID,
		PrincipalID:      signal.PrincipalID,
		Response:         response,
		InitialSynthesis: initialSynthesis,
		MetaSynthesis:    metaSynthesis,
		ConflictPolicy:   i.config.ConflictPolicy,
		Confidence:       finalConfidence,
		ModuleResults:    results,
		Plan:             plan,
		TotalLatency:     time.Since(start),
		Timestamp:        time.Now(),
	}, nil
}

func (i *Integrator) effectiveWeights(results map[types.ModuleID]types.ModuleResult) map[types.ModuleID]float64 {
	weights := make(map[types.ModuleID]float64, len(i.config.Weights))
	for key, value := range i.config.Weights {
		weights[key] = value
	}

	if regulation, ok := results[types.Regulation]; ok {
		if urgency, ok := regulation.Metadata["urgency_status"].(string); ok && urgency == "Critical" {
			weights[types.Regulation] += 0.08
			weights[types.Decision] += 0.04
			weights[types.Thinking] -= 0.05
			weights[types.Pattern] -= 0.03
		}
	}

	return weights
}

func extractPlanSteps(output string) []types.PlanStep {
	lines := strings.Split(output, "\n")
	steps := make([]types.PlanStep, 0)

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}

		if description, ok := stripPlanPrefix(line); ok {
			steps = append(steps, types.PlanStep{
				Index:       len(steps) + 1,
				Description: description,
				Status:      "pending",
			})
		}
	}

	return steps
}

func stripPlanPrefix(line string) (string, bool) {
	for i, ch := range line {
		if ch < '0' || ch > '9' {
			if i > 0 && (ch == '.' || ch == ')') {
				return strings.TrimSpace(line[i+1:]), true
			}
			break
		}
	}

	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
		return strings.TrimSpace(line[2:]), true
	}

	return "", false
}
