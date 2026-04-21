package cortex

import (
	"strings"
	"testing"
	"time"

	"brain/pkg/types"
)

func TestSanitizeSignalTruncatesAndFillsEmptyInput(t *testing.T) {
	signal := types.Signal{Raw: ""}
	sanitized, meta := SanitizeSignal(signal, types.Thinking)
	if sanitized.Raw == "" {
		t.Fatal("expected fallback raw input")
	}
	if meta["input_empty"] != true {
		t.Fatal("expected input_empty metadata")
	}

	longSignal := types.Signal{Raw: strings.Repeat("a", MaxModuleInputChars+100)}
	sanitized, meta = SanitizeSignal(longSignal, types.Thinking)
	if len(sanitized.Raw) != MaxModuleInputChars {
		t.Fatalf("expected truncated input length %d, got %d", MaxModuleInputChars, len(sanitized.Raw))
	}
	if meta["input_truncated"] != true {
		t.Fatal("expected input_truncated metadata")
	}
}

func TestFinalizeResultClampsConfidenceAndOutput(t *testing.T) {
	result := FinalizeResult(types.Decision, types.Signal{}, time.Now(), "", 1.4, map[string]interface{}{}, nil)
	if result.Output == "" {
		t.Fatal("expected non-empty output")
	}
	if result.Confidence > 0.99 || result.Confidence < 0.05 {
		t.Fatalf("expected clamped confidence, got %f", result.Confidence)
	}
	if result.Metadata["confidence_band"] == "" {
		t.Fatal("expected confidence band metadata")
	}
}
