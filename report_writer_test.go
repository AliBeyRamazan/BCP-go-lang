package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brain/pkg/types"
)

func TestWriteTextReportsCreatesLatestAndSessionFiles(t *testing.T) {
	originalWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	tempDir := t.TempDir()
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(originalWD)
	})

	signal := types.Signal{
		ID:          "sig-1",
		SessionID:   "session-1",
		TenantID:    "tenant-1",
		PrincipalID: "principal-1",
		Role:        "assistant",
	}
	fusion := types.FusionResult{
		Response:     "Detailed final report body",
		Confidence:   0.91,
		TotalLatency: 150 * time.Millisecond,
	}

	written, err := writeTextReports(signal, fusion, 64)
	if err != nil {
		t.Fatalf("writeTextReports: %v", err)
	}
	if len(written) != 2 {
		t.Fatalf("expected 2 written paths, got %d", len(written))
	}

	latestPath := filepath.Join(tempDir, reportDir, "latest-report.txt")
	sessionPath := filepath.Join(tempDir, reportDir, "tenant-1__session-1.txt")

	for _, path := range []string{latestPath, sessionPath} {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read report %s: %v", path, err)
		}
		text := string(content)
		if !strings.Contains(text, "Central Meta-Brain Final Report") {
			t.Fatalf("report %s missing title", path)
		}
		if !strings.Contains(text, fusion.Response) {
			t.Fatalf("report %s missing body", path)
		}
	}
}
