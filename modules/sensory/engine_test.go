package sensory

import "testing"

func TestAnalyzeInputFlagsNoiseAndLanguage(t *testing.T) {
	engine := NewSensoryEngine(nil)

	result := engine.AnalyzeInput("Salam!!! @@## bu bir TEST mesajidir ???")
	if result.DetectedLanguage == "" {
		t.Fatal("expected detected language")
	}
	if result.TokenCount == 0 {
		t.Fatal("expected tokens to be produced")
	}
	if result.NormalizedInput == "" {
		t.Fatal("expected normalized input")
	}
}

func TestAnalyzeInputTruncatesLongTokenStream(t *testing.T) {
	engine := NewSensoryEngine(nil)

	longInput := ""
	for i := 0; i < 700; i++ {
		longInput += "token "
	}

	result := engine.AnalyzeInput(longInput)
	if !result.Truncated {
		t.Fatal("expected long input to be truncated")
	}
	if result.TokenCount != engine.cfg.MaxTokenLength {
		t.Fatalf("expected token count to match max token length, got %d", result.TokenCount)
	}
}

func TestAnalyzeInputDetectsAzerbaijaniText(t *testing.T) {
	engine := NewSensoryEngine(nil)

	result := engine.AnalyzeInput("Ramazanov Əli cinayət hüququ imtahanından iki dəfə əla üç dəfə zəif qiymət alıb bunun səbəb nə ola bilər")
	if result.DetectedLanguage != "az" {
		t.Fatalf("expected Azerbaijani language detection, got %q", result.DetectedLanguage)
	}
	if result.LanguageConfidence < 0.70 {
		t.Fatalf("expected stronger Azerbaijani confidence, got %f", result.LanguageConfidence)
	}
}
