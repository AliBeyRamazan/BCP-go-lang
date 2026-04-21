package thinking

import (
	"context"
	"testing"

	"brain/pkg/ml"
)

func TestBrainThinkProducesReasoningMetadata(t *testing.T) {
	engine := NewThinkingEngine(ml.NewGeminiClient(""), ml.NewInferenceEngine())
	result := engine.BrainThink(context.Background(), "analyze the architecture and choose the safest fix")

	if len(result.Analysis.ReasoningSteps) == 0 {
		t.Fatal("expected reasoning steps")
	}
	if len(result.Analysis.SelfConsistencySamples) == 0 {
		t.Fatal("expected self consistency samples")
	}
	if result.Confidence <= 0 {
		t.Fatal("expected positive confidence")
	}
}
