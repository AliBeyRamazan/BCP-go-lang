package regulation

import (
	"context"
	"testing"

	"brain/pkg/ml"
	"brain/pkg/types"
)

func TestHomeostaticControlDetectsUrgency(t *testing.T) {
	engine := NewRegulationEngine(ml.NewGeminiClient(""))
	result := engine.HomeostaticControl(context.Background(), types.Signal{
		SessionID: "sess-1",
		Raw:       "critical production error please help immediately",
	})

	if result.Analysis.UrgencyScore <= 0 {
		t.Fatal("expected urgency score")
	}
	if result.Analysis.SentimentClass == "" {
		t.Fatal("expected sentiment class")
	}
}
