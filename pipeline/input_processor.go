package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"brain/pkg/ml"
	"brain/pkg/types"
)

type InputProcessor struct {
	gemini *ml.GeminiClient
}

func NewInputProcessor(gemini *ml.GeminiClient) *InputProcessor {
	return &InputProcessor{gemini: gemini}
}

// Decompose breaks the input into specialized components for the cortex modules.
func (p *InputProcessor) Decompose(ctx context.Context, input string) (map[types.ModuleID]string, error) {
	prompt := fmt.Sprintf(`Decompose this user input into 7 technical sub-tasks for specialized AI modules.
Response must be a valid JSON with keys: sensory, pattern, thinking, memory, decision, planning, regulation.
Values should be specialized instructions that tell each module:
- what to analyze
- what risks to detect
- what evidence to produce
- what output shape to send to the central brain
Input: %s`, input)

	resp, err := p.gemini.Ask(ctx, prompt)
	if err != nil {
		return nil, err
	}

	cleanJSON := extractJSONPayload(resp)

	var decomposition map[types.ModuleID]string
	if err := json.Unmarshal([]byte(cleanJSON), &decomposition); err != nil {
		// Fallback: Send raw message to all if decomposition fails
		return p.fallback(input), nil
	}

	return decomposition, nil
}

func (p *InputProcessor) fallback(input string) map[types.ModuleID]string {
	return map[types.ModuleID]string{
		types.Sensory:    "Normalize, classify language, detect ambiguity/noise, and produce a perception report for: " + input,
		types.Pattern:    "Detect semantic patterns, intents, and similar experiences, then report the strongest matches for: " + input,
		types.Thinking:   "Perform logical reasoning, compare solution paths, and produce a detailed analytical report for: " + input,
		types.Memory:     "Retrieve historical context, compress relevant memory, and report memory support for: " + input,
		types.Decision:   "Score strategies, apply guardrails, estimate risk, and report the safest recommendation for: " + input,
		types.Planning:   "Turn the request into a stepwise execution plan with milestones and dependencies for: " + input,
		types.Regulation: "Assess sentiment, urgency, emotional tone, and risk moderation needs for: " + input,
	}
}

func extractJSONPayload(resp string) string {
	resp = strings.TrimSpace(resp)
	start := strings.Index(resp, "{")
	end := strings.LastIndex(resp, "}")
	if start >= 0 && end > start {
		return resp[start : end+1]
	}
	return resp
}
