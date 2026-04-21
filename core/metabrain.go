package core

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"brain/pkg/ml"
	"brain/pkg/types"
)

type MetaBrain struct {
	generator *ml.GeminiClient
}

func NewMetaBrain(generator *ml.GeminiClient) *MetaBrain {
	return &MetaBrain{generator: generator}
}

func (m *MetaBrain) SecondPass(ctx context.Context, signal types.Signal, results map[types.ModuleID]types.ModuleResult, initial string, conflictPolicy string) (string, error) {
	if len(results) <= 1 {
		return initial, nil
	}

	moduleIDs := make([]string, 0, len(results))
	summaries := make([]string, 0, len(results))
	for id, result := range results {
		moduleIDs = append(moduleIDs, string(id))
		summaries = append(summaries, fmt.Sprintf("[%s | confidence=%.2f]\n%s", id, result.Confidence, strings.TrimSpace(result.Output)))
	}
	sort.Strings(moduleIDs)
	sort.Strings(summaries)

	fallback := m.fallbackSecondPass(signal, initial, summaries)
	if m.generator == nil {
		return fallback, nil
	}

	prompt := fmt.Sprintf(`Act as the Central Meta-Brain.
You are performing a second-pass reasoning stage after all cortex modules have completed.

Conflict policy: %s
Tenant: %s
Session: %s
Input: %s

Module outputs:
%s

Initial weighted synthesis:
%s

Return one final integrated answer that:
1. Resolves conflicts across modules.
2. Prioritizes factual consistency and safety.
3. Produces a detailed report with these sections: Executive Summary, Cross-Module Consensus, Risks, Recommendations.
4. Includes actionable next steps when appropriate.
5. Avoids repeating raw module text verbatim.`, conflictPolicy, signal.TenantID, signal.SessionID, signal.Raw, strings.Join(summaries, "\n\n"), initial)

	response, err := m.generator.Ask(ctx, prompt)
	if err != nil || strings.TrimSpace(response) == "" {
		return fallback, nil
	}
	return response, nil
}

func (m *MetaBrain) fallbackSecondPass(signal types.Signal, initial string, summaries []string) string {
	builder := strings.Builder{}
	builder.WriteString("Executive Summary:\n")
	builder.WriteString(strings.TrimSpace(initial))
	if len(summaries) > 0 {
		builder.WriteString("\n\nCross-Module Consensus:\n")
		builder.WriteString("- Cross-cortex review completed for signal ")
		builder.WriteString(signal.ID)
		builder.WriteString(".")
		builder.WriteString("\n- Final response should use the fused specialist evidence set.")
		builder.WriteString("\n\nRisks:\n- If any specialist reports uncertainty, prefer reversible next steps.")
		builder.WriteString("\n\nRecommendations:\n- Use the planning and decision outputs to drive execution.")
	}
	return builder.String()
}
