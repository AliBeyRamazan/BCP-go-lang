package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"brain/pipeline"
	"brain/pkg/storage"
	"brain/pkg/types"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestMCPServerTenantIsolationOnMemoryResource(t *testing.T) {
	cfg := types.BrainConfig{
		ProcessTimeout: 5 * time.Second,
		MemoryDir:      "./data/memory-test",
		AuditDir:       t.TempDir(),
		MCPAPIKeys:     []string{"secret"},
	}
	memStore := storage.NewSimpleMemoryStore()
	_ = memStore.Store(types.WithTenant(context.Background(), "tenant-a"), "session-1", "assistant", "tenant a secret")
	_ = memStore.Store(types.WithTenant(context.Background(), "tenant-b"), "session-1", "assistant", "tenant b secret")

	orch := pipeline.NewOrchestrator(cfg, memStore, testLogger())
	pipe := pipeline.NewPipeline(orch, testLogger())
	orch.Start(context.Background())

	server, err := NewServer(cfg, orch, pipe, memStore, testLogger())
	if err != nil {
		t.Fatalf("unexpected mcp init error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/mcp/resource?uri=brain://memory/session/session-1", nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("X-Tenant-ID", "tenant-a")
	rec := httptest.NewRecorder()

	server.handleResource(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !bytes.Contains([]byte(body), []byte("tenant a secret")) {
		t.Fatalf("expected tenant-scoped content, got %s", body)
	}
	if bytes.Contains([]byte(body), []byte("tenant b secret")) {
		t.Fatalf("expected tenant isolation, got %s", body)
	}
}

func TestMCPServerListsToolSchemas(t *testing.T) {
	cfg := types.BrainConfig{
		ProcessTimeout: 5 * time.Second,
		MemoryDir:      "./data/memory-test",
		AuditDir:       t.TempDir(),
		MCPAPIKeys:     []string{"secret"},
	}
	memStore := storage.NewSimpleMemoryStore()
	orch := pipeline.NewOrchestrator(cfg, memStore, testLogger())
	pipe := pipeline.NewPipeline(orch, testLogger())

	server, err := NewServer(cfg, orch, pipe, memStore, testLogger())
	if err != nil {
		t.Fatalf("unexpected mcp init error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/mcp/tools", nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("X-Tenant-ID", "tenant-a")
	rec := httptest.NewRecorder()

	server.handleTools(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var tools []ToolSchema
	if err := json.Unmarshal(rec.Body.Bytes(), &tools); err != nil {
		t.Fatalf("unexpected json error: %v", err)
	}
	if len(tools) == 0 {
		t.Fatal("expected at least one tool schema")
	}
}

func TestMCPServerRateLimitTriggers(t *testing.T) {
	cfg := types.BrainConfig{
		ProcessTimeout:     5 * time.Second,
		MemoryDir:          "./data/memory-test",
		AuditDir:           t.TempDir(),
		MCPAPIKeys:         []string{"secret"},
		RateLimitPerMinute: 1,
	}
	memStore := storage.NewSimpleMemoryStore()
	orch := pipeline.NewOrchestrator(cfg, memStore, testLogger())
	pipe := pipeline.NewPipeline(orch, testLogger())

	server, err := NewServer(cfg, orch, pipe, memStore, testLogger())
	if err != nil {
		t.Fatalf("unexpected mcp init error: %v", err)
	}

	principal := Principal{TenantID: "tenant-a", PrincipalID: "principal-a", Role: "assistant"}
	if !server.allowRate(principal, "brain.chat") {
		t.Fatal("expected first request to pass rate limit")
	}
	if server.allowRate(principal, "brain.chat") {
		t.Fatal("expected second request to be rate-limited")
	}
}

func TestMCPHealthStatusToolAvailableForAdmin(t *testing.T) {
	cfg := types.BrainConfig{
		ProcessTimeout: 5 * time.Second,
		MemoryDir:      "./data/memory-test",
		AuditDir:       t.TempDir(),
		MCPAPIKeys:     []string{"secret"},
	}
	memStore := storage.NewSimpleMemoryStore()
	orch := pipeline.NewOrchestrator(cfg, memStore, testLogger())
	pipe := pipeline.NewPipeline(orch, testLogger())

	server, err := NewServer(cfg, orch, pipe, memStore, testLogger())
	if err != nil {
		t.Fatalf("unexpected mcp init error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/mcp/tools", nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("X-Tenant-ID", "tenant-a")
	req.Header.Set("X-Role", "admin")
	rec := httptest.NewRecorder()

	server.handleTools(rec, req)

	var tools []ToolSchema
	if err := json.Unmarshal(rec.Body.Bytes(), &tools); err != nil {
		t.Fatalf("unexpected json error: %v", err)
	}
	found := false
	for _, tool := range tools {
		if tool.Name == "brain.health.status" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected brain.health.status to be listed for admin role")
	}
}
