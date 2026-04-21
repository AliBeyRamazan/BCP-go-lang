package core

import (
	"testing"

	"brain/pkg/types"
)

func TestBuildRiskMatrixHandlesMemoryChunkMetadata(t *testing.T) {
	results := map[types.ModuleID]types.ModuleResult{
		types.Memory: {
			Confidence: 0.8,
			Metadata: map[string]interface{}{
				"retrieved_chunks": []map[string]interface{}{
					{"content": "x"},
				},
			},
		},
	}

	got := buildRiskMatrix(results)
	if got != "- memory: risk=low" {
		t.Fatalf("unexpected risk matrix: %s", got)
	}
}
