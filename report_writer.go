package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"brain/pkg/types"
)

const reportDir = "data/reports"

func writeTextReports(signal types.Signal, fusion types.FusionResult, maxSessionIDLength int) ([]string, error) {
	if strings.TrimSpace(fusion.Response) == "" {
		return nil, fmt.Errorf("empty fusion response")
	}

	sessionID := types.NormalizeIdentifier(signal.SessionID, "default", maxSessionIDLength)
	tenantID := types.NormalizeIdentifier(signal.TenantID, "default", maxSessionIDLength)
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return nil, fmt.Errorf("create report directory: %w", err)
	}

	reportBody := buildTextReport(signal, fusion)
	latestPath := filepath.Join(reportDir, "latest-report.txt")
	sessionPath := filepath.Join(reportDir, fmt.Sprintf("%s__%s.txt", tenantID, sessionID))

	written := make([]string, 0, 2)
	for _, path := range []string{latestPath, sessionPath} {
		if err := os.WriteFile(path, []byte(reportBody), 0o644); err != nil {
			return written, fmt.Errorf("write report %s: %w", path, err)
		}
		written = append(written, path)
	}

	return written, nil
}

func buildTextReport(signal types.Signal, fusion types.FusionResult) string {
	var b strings.Builder
	b.WriteString("Central Meta-Brain Final Report\n")
	b.WriteString("===============================\n")
	b.WriteString(fmt.Sprintf("Signal ID: %s\n", signal.ID))
	b.WriteString(fmt.Sprintf("Session ID: %s\n", signal.SessionID))
	b.WriteString(fmt.Sprintf("Tenant ID: %s\n", signal.TenantID))
	b.WriteString(fmt.Sprintf("Principal ID: %s\n", signal.PrincipalID))
	b.WriteString(fmt.Sprintf("Role: %s\n", signal.Role))
	b.WriteString(fmt.Sprintf("Generated At: %s\n", time.Now().UTC().Format(time.RFC3339)))
	b.WriteString(fmt.Sprintf("Confidence: %.2f\n", fusion.Confidence))
	b.WriteString(fmt.Sprintf("Total Latency: %s\n", fusion.TotalLatency))
	b.WriteString("\n")
	b.WriteString(strings.TrimSpace(fusion.Response))
	b.WriteString("\n")
	return b.String()
}
