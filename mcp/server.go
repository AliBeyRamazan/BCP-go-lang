package mcp

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"brain/pipeline"
	"brain/pkg/storage"
	"brain/pkg/types"
)

type Principal struct {
	TenantID    string `json:"tenant_id"`
	PrincipalID string `json:"principal_id"`
	Role        string `json:"role"`
}

type ToolSchema struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

type ResourceDescriptor struct {
	URI         string `json:"uri"`
	Description string `json:"description"`
}

type InvokeRequest struct {
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
}

type AuditLogger struct {
	mu       sync.Mutex
	path     string
	lastHash string
}

func NewAuditLogger(baseDir string) (*AuditLogger, error) {
	if baseDir == "" {
		baseDir = "./data/audit"
	}
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return nil, err
	}
	return &AuditLogger{path: filepath.Join(baseDir, "audit.log")}, nil
}

func (a *AuditLogger) Log(event map[string]any) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	event["timestamp"] = time.Now().Format(time.RFC3339Nano)
	event["prev_hash"] = a.lastHash
	payload, _ := json.Marshal(event)
	hash := sha256.Sum256(payload)
	event["hash"] = hex.EncodeToString(hash[:])
	payload, _ = json.Marshal(event)
	file, err := os.OpenFile(a.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = file.Write(append(payload, '\n'))
	a.lastHash = event["hash"].(string)
}

type rateState struct {
	windowStart time.Time
	count       int
}

type Server struct {
	cfg    types.BrainConfig
	orch   *pipeline.Orchestrator
	pipe   *pipeline.Pipeline
	memory *storage.SimpleMemoryStore
	logger *slog.Logger
	audit  *AuditLogger
	rateMu sync.Mutex
	rates  map[string]rateState
}

func NewServer(cfg types.BrainConfig, orch *pipeline.Orchestrator, pipe *pipeline.Pipeline, memory *storage.SimpleMemoryStore, logger *slog.Logger) (*Server, error) {
	audit, err := NewAuditLogger(cfg.AuditDir)
	if err != nil {
		return nil, err
	}
	return &Server{
		cfg:    cfg,
		orch:   orch,
		pipe:   pipe,
		memory: memory,
		logger: logger,
		audit:  audit,
		rates:  make(map[string]rateState),
	}, nil
}

func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("/mcp/tools", s.handleTools)
	mux.HandleFunc("/mcp/resources", s.handleResources)
	mux.HandleFunc("/mcp/resource", s.handleResource)
	mux.HandleFunc("/mcp/invoke", s.handleInvoke)
}

func (s *Server) handleTools(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	tools := s.allowedTools(principal.Role)
	s.auditEvent("tools.list", principal, map[string]any{"count": len(tools)})
	writeJSON(w, http.StatusOK, tools)
}

func (s *Server) handleResources(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	resources := []ResourceDescriptor{
		{URI: "brain://modules", Description: "Registered cortex modules"},
		{URI: "brain://memory/session/{session_id}", Description: "Tenant-scoped session memory"},
		{URI: "brain://memory/search/{query}", Description: "Tenant-scoped semantic memory search"},
	}
	s.auditEvent("resources.list", principal, map[string]any{"count": len(resources)})
	writeJSON(w, http.StatusOK, resources)
}

func (s *Server) handleResource(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r)
	if !ok {
		return
	}

	uri := strings.TrimSpace(r.URL.Query().Get("uri"))
	if uri == "" {
		http.Error(w, "missing resource uri", http.StatusBadRequest)
		return
	}
	if !s.allowResource(principal.Role, uri) {
		http.Error(w, "resource access denied", http.StatusForbidden)
		return
	}

	ctx := types.WithTenant(r.Context(), principal.TenantID)
	switch {
	case uri == "brain://modules":
		writeJSON(w, http.StatusOK, map[string]any{"modules": s.orch.ModuleIDs()})
	case strings.HasPrefix(uri, "brain://memory/session/"):
		sessionID := strings.TrimPrefix(uri, "brain://memory/session/")
		content, err := s.memory.Retrieve(ctx, sessionID, 10)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"session_id": sessionID, "content": content})
	case strings.HasPrefix(uri, "brain://memory/search/"):
		query := strings.TrimPrefix(uri, "brain://memory/search/")
		content, err := s.memory.Search(ctx, query, 5)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"query": query, "content": content})
	default:
		http.Error(w, "unknown resource uri", http.StatusNotFound)
		return
	}

	s.auditEvent("resource.read", principal, map[string]any{"uri": uri})
}

func (s *Server) handleInvoke(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r)
	if !ok {
		return
	}

	var req InvokeRequest
	r.Body = http.MaxBytesReader(w, r.Body, s.maxInputBytes())
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		http.Error(w, "invalid invoke request", http.StatusBadRequest)
		return
	}
	if !s.allowTool(principal.Role, req.Tool) {
		http.Error(w, "tool access denied", http.StatusForbidden)
		return
	}
	if !s.allowRate(principal, req.Tool) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}

	ctx := types.WithTenant(r.Context(), principal.TenantID)
	switch req.Tool {
	case "brain.chat":
		message, _ := req.Arguments["message"].(string)
		sessionID, _ := req.Arguments["session_id"].(string)
		sessionID = types.NormalizeIdentifier(sessionID, "default", s.maxSessionIDLength())
		message = strings.TrimSpace(message)
		if message == "" {
			http.Error(w, "message is required", http.StatusBadRequest)
			return
		}
		if len(message) > int(s.maxInputBytes()) {
			http.Error(w, "message too large", http.StatusRequestEntityTooLarge)
			return
		}

		signal := types.Signal{
			ID:          fmt.Sprintf("sig-%d", time.Now().UnixNano()),
			SessionID:   sessionID,
			TenantID:    principal.TenantID,
			PrincipalID: principal.PrincipalID,
			Role:        principal.Role,
			Raw:         message,
			Timestamp:   time.Now(),
		}

		resultCh, errCh := s.pipe.SubmitTracked(signal)
		select {
		case fusion := <-resultCh:
			s.auditEvent("tool.invoke", principal, map[string]any{"tool": req.Tool, "signal_id": fusion.SignalID})
			writeJSON(w, http.StatusOK, fusion)
		case err := <-errCh:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		case <-time.After(s.cfg.ProcessTimeout):
			s.pipe.Cancel(signal.ID, context.DeadlineExceeded)
			http.Error(w, "brain invoke timeout", http.StatusGatewayTimeout)
		}
	case "brain.memory.retrieve":
		sessionID, _ := req.Arguments["session_id"].(string)
		sessionID = types.NormalizeIdentifier(sessionID, "default", s.maxSessionIDLength())
		limit := parseInt(req.Arguments["limit"], 10)
		content, err := s.memory.Retrieve(ctx, sessionID, limit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.auditEvent("tool.invoke", principal, map[string]any{"tool": req.Tool, "session_id": sessionID})
		writeJSON(w, http.StatusOK, map[string]any{"content": content})
	case "brain.memory.search":
		query, _ := req.Arguments["query"].(string)
		query = strings.TrimSpace(query)
		if query == "" {
			http.Error(w, "query is required", http.StatusBadRequest)
			return
		}
		topK := parseInt(req.Arguments["top_k"], 5)
		content, err := s.memory.Search(ctx, query, topK)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.auditEvent("tool.invoke", principal, map[string]any{"tool": req.Tool, "query": query})
		writeJSON(w, http.StatusOK, map[string]any{"content": content})
	case "brain.health.modules":
		s.auditEvent("tool.invoke", principal, map[string]any{"tool": req.Tool})
		writeJSON(w, http.StatusOK, map[string]any{"modules": s.orch.ModuleIDs()})
	case "brain.health.status":
		s.auditEvent("tool.invoke", principal, map[string]any{"tool": req.Tool})
		writeJSON(w, http.StatusOK, map[string]any{
			"modules": s.orch.ModuleIDs(),
			"health":  s.orch.ModuleHealth(),
			"pending": s.pipe.PendingCount(),
		})
	default:
		http.Error(w, "unknown tool", http.StatusNotFound)
	}
}

func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	token := strings.TrimSpace(r.Header.Get("Authorization"))
	token = strings.TrimPrefix(token, "Bearer ")
	if len(s.cfg.MCPAPIKeys) > 0 {
		valid := false
		for _, allowed := range s.cfg.MCPAPIKeys {
			allowed = strings.TrimSpace(allowed)
			if token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(allowed)) == 1 {
				valid = true
				break
			}
		}
		if !valid {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return Principal{}, false
		}
	}

	tenantID := strings.TrimSpace(r.Header.Get("X-Tenant-ID"))
	tenantID = types.NormalizeIdentifier(tenantID, "default", s.maxSessionIDLength())
	principalID := strings.TrimSpace(r.Header.Get("X-Principal-ID"))
	principalID = types.NormalizeIdentifier(principalID, "anonymous", s.maxSessionIDLength())
	role := strings.TrimSpace(r.Header.Get("X-Role"))
	if role == "" {
		role = "assistant"
	}

	return Principal{
		TenantID:    tenantID,
		PrincipalID: principalID,
		Role:        role,
	}, true
}

func (s *Server) allowedTools(role string) []ToolSchema {
	toolSet := []ToolSchema{
		{
			Name:        "brain.chat",
			Description: "Run the full multi-cortex brain pipeline for a tenant-scoped message.",
			InputSchema: map[string]any{"message": "string", "session_id": "string"},
		},
		{
			Name:        "brain.memory.retrieve",
			Description: "Read tenant-scoped memory for a session.",
			InputSchema: map[string]any{"session_id": "string", "limit": "integer"},
		},
		{
			Name:        "brain.memory.search",
			Description: "Search tenant-scoped long-term memory.",
			InputSchema: map[string]any{"query": "string", "top_k": "integer"},
		},
		{
			Name:        "brain.health.modules",
			Description: "Inspect registered cortex modules.",
			InputSchema: map[string]any{},
		},
		{
			Name:        "brain.health.status",
			Description: "Inspect module health and pending pipeline state.",
			InputSchema: map[string]any{},
		},
	}

	allowed := make([]ToolSchema, 0, len(toolSet))
	for _, tool := range toolSet {
		if s.allowTool(role, tool.Name) {
			allowed = append(allowed, tool)
		}
	}
	return allowed
}

func (s *Server) allowTool(role, tool string) bool {
	switch role {
	case "admin", "system":
		return true
	case "analyst":
		return tool != "brain.health.modules" && tool != "brain.health.status"
	default:
		return tool == "brain.chat" || strings.HasPrefix(tool, "brain.memory.")
	}
}

func (s *Server) allowResource(role, uri string) bool {
	switch {
	case uri == "brain://modules":
		return role == "admin" || role == "system"
	case strings.HasPrefix(uri, "brain://memory/"):
		return true
	default:
		return false
	}
}

func (s *Server) auditEvent(action string, principal Principal, details map[string]any) {
	payload := map[string]any{
		"action":       action,
		"tenant_id":    principal.TenantID,
		"principal_id": principal.PrincipalID,
		"role":         principal.Role,
		"details":      details,
	}
	s.audit.Log(payload)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func parseInt(value any, fallback int) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return fallback
	}
}

func (s *Server) maxInputBytes() int64 {
	if s.cfg.MaxInputBytes > 0 {
		return s.cfg.MaxInputBytes
	}
	return 32 << 10
}

func (s *Server) maxSessionIDLength() int {
	if s.cfg.MaxSessionIDLength > 0 {
		return s.cfg.MaxSessionIDLength
	}
	return 64
}

func (s *Server) allowRate(principal Principal, tool string) bool {
	limit := s.cfg.RateLimitPerMinute
	if limit <= 0 {
		limit = 60
	}

	key := principal.TenantID + "::" + principal.PrincipalID + "::" + tool
	now := time.Now().UTC().Truncate(time.Minute)

	s.rateMu.Lock()
	defer s.rateMu.Unlock()

	state := s.rates[key]
	if !state.windowStart.Equal(now) {
		state = rateState{windowStart: now}
	}
	if state.count >= limit {
		s.auditEvent("rate.limit", principal, map[string]any{"tool": tool, "limit": limit})
		return false
	}
	state.count++
	s.rates[key] = state
	return true
}
