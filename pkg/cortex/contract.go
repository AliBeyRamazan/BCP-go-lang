package cortex

import (
	"strings"
	"time"

	"brain/pkg/types"
)

const (
	MaxModuleInputChars  = 4096
	MaxModuleOutputChars = 8192
)

func SanitizeSignal(signal types.Signal, moduleID types.ModuleID) (types.Signal, map[string]interface{}) {
	sanitized := signal
	if sanitized.Metadata == nil {
		sanitized.Metadata = make(map[string]interface{})
	}

	raw := strings.ReplaceAll(strings.TrimSpace(signal.Raw), "\x00", "")
	wasEmpty := raw == ""
	if wasEmpty {
		raw = "no input provided for " + string(moduleID)
	}

	truncated := false
	if len(raw) > MaxModuleInputChars {
		raw = raw[:MaxModuleInputChars]
		truncated = true
	}
	sanitized.Raw = raw

	metadata := map[string]interface{}{
		"module_contract_version": "v2",
		"input_empty":             wasEmpty,
		"input_truncated":         truncated,
		"input_chars":             len(raw),
		"input_preview":           preview(raw, 160),
	}
	return sanitized, metadata
}

func FinalizeResult(moduleID types.ModuleID, signal types.Signal, start time.Time, output string, confidence float64, metadata map[string]interface{}, err error) types.ModuleResult {
	if metadata == nil {
		metadata = make(map[string]interface{})
	}

	output = strings.TrimSpace(strings.ReplaceAll(output, "\x00", ""))
	if output == "" && err == nil {
		output = "No actionable output generated."
	}
	if len(output) > MaxModuleOutputChars {
		output = output[:MaxModuleOutputChars]
		metadata["output_truncated"] = true
	}

	confidence = clamp(confidence, 0.05, 0.99)
	metadata["output_chars"] = len(output)
	metadata["output_preview"] = preview(output, 220)
	metadata["confidence_band"] = confidenceBand(confidence)

	return types.ModuleResult{
		ModuleID:   moduleID,
		Signal:     signal,
		Output:     output,
		Confidence: confidence,
		Latency:    time.Since(start),
		Metadata:   metadata,
		Error:      err,
		Done:       true,
	}
}

func preview(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max] + "..."
}

func clamp(value, min, max float64) float64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func confidenceBand(value float64) string {
	switch {
	case value >= 0.85:
		return "high"
	case value >= 0.65:
		return "medium"
	default:
		return "low"
	}
}
