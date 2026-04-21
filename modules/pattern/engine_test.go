package pattern

import (
	"context"
	"strings"
	"testing"

	"brain/pkg/ml"
	"brain/pkg/storage"
)

func TestAnalyzeDetectsIntentAndPatterns(t *testing.T) {
	engine := NewPatternEngine(ml.NewInferenceEngine(), storage.NewSimpleMemoryStore())

	result := engine.Analyze(context.Background(), "please analyze the system and create a plan to fix the failing test", "sess-1")
	if len(result.Analysis.Intents) == 0 {
		t.Fatal("expected at least one detected intent")
	}
	if len(result.Analysis.DetectedPatterns) == 0 {
		t.Fatal("expected at least one detected pattern")
	}
	if !strings.Contains(strings.ToLower(result.Output), "intents:") {
		t.Fatalf("expected rendered output to include intents, got %q", result.Output)
	}
}

func TestAnalyzeUsesExperienceHits(t *testing.T) {
	store := storage.NewSimpleMemoryStore()
	_ = store.Store(context.Background(), "sess-1", "assistant", "build a testing plan for the pipeline")

	engine := NewPatternEngine(ml.NewInferenceEngine(), store)
	result := engine.Analyze(context.Background(), "need a plan for pipeline testing", "sess-1")
	if len(result.Analysis.ExperienceHits) == 0 {
		t.Fatal("expected similar experiences to be returned")
	}
}

func TestAnalyzeSkipsLongReportLikeExperienceHits(t *testing.T) {
	store := storage.NewSimpleMemoryStore()
	_ = store.Store(context.Background(), "sess-1", "assistant", "Central Meta-Brain Final Report Confidence Matrix Risk Matrix Evidence Map")

	engine := NewPatternEngine(ml.NewInferenceEngine(), store)
	result := engine.Analyze(context.Background(), "why did the student get weak and excellent grades in law exam", "sess-1")
	if len(result.Analysis.ExperienceHits) != 0 {
		t.Fatalf("expected report-like memory lines to be skipped, got %+v", result.Analysis.ExperienceHits)
	}
}

func TestAnalyzeSkipsSummarizedAnalyticalReportHits(t *testing.T) {
	store := storage.NewSimpleMemoryStore()
	_ = store.Store(context.Background(), "sess-1", "assistant", "Central Meta-Brain Final Report\n\nExecutive Context:\n- Signal ID: sig-1\n\nConfidence Matrix:\n- pattern: confidence=0.70")

	engine := NewPatternEngine(ml.NewInferenceEngine(), store)
	result := engine.Analyze(context.Background(), "why did the student get weak and excellent grades in law exam", "sess-1")
	if len(result.Analysis.ExperienceHits) != 0 {
		t.Fatalf("expected summarized analytical report hits to be skipped, got %+v", result.Analysis.ExperienceHits)
	}
}

func TestAnalyzeUsesSubjectInsteadOfInstructionWrapper(t *testing.T) {
	store := storage.NewSimpleMemoryStore()
	_ = store.Store(context.Background(), "sess-1", "assistant", "cinayət hüququ imtahanında qarışıq nəticələr adətən qeyri-sabit hazırlıq və mövzu boşluqlarını göstərir")
	_ = store.Store(context.Background(), "sess-2", "assistant", "Central Meta-Brain Final Report\nConfidence Matrix:\n- pattern: confidence=0.80")

	engine := NewPatternEngine(ml.NewInferenceEngine(), store)
	result := engine.Analyze(context.Background(), "Detect semantic patterns, intents, and similar experiences, then report the strongest matches for: Ramazanov Əli cinayət hüququ imtahanından iki dəfə əla 3 dəfə zəif qiymət alıb bunun səbəb nə ola bilər", "sess-1")
	for _, hit := range result.Analysis.ExperienceHits {
		if strings.Contains(strings.ToLower(hit.Summary), "previous analytical report available") {
			t.Fatalf("expected wrapper/report contamination to be absent, got %+v", result.Analysis.ExperienceHits)
		}
	}
}
