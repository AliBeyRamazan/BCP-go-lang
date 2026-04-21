package memory

import (
	"context"
	"testing"

	"brain/pkg/storage"
)

func TestAnalyzeMemoryUsesSessionAndSearchSources(t *testing.T) {
	store := storage.NewSimpleMemoryStore()
	ctx := context.Background()
	_ = store.Store(ctx, "sess-1", "user", "student failed criminal law exam twice and needs analysis")
	_ = store.Store(ctx, "sess-1", "assistant", "previous assessment mentions unstable performance and topic gaps")
	_ = store.Store(ctx, "sess-2", "assistant", "criminal law exam patterns show mixed strong and weak grades")

	engine := NewMemoryEngine(nil, store)
	result := engine.AnalyzeMemory(ctx, "sess-1", "why did the student get weak and excellent grades in criminal law")

	if len(result.Analysis.RetrievedChunks) == 0 {
		t.Fatalf("expected retrieved chunks")
	}

	foundSession := false
	foundSearch := false
	for _, chunk := range result.Analysis.RetrievedChunks {
		if chunk.Source == "session_history" {
			foundSession = true
		}
		if chunk.Source == "global_search" {
			foundSearch = true
		}
	}
	if !foundSession {
		t.Fatalf("expected session history chunk")
	}
	if !foundSearch {
		t.Fatalf("expected global search chunk")
	}
}
