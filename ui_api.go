package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"brain/pipeline"
	"brain/pkg/storage"
	"brain/pkg/types"
)

const sessionLogPath = "data/sessions/sessions.jsonl"

type backendAPI struct {
	cfg       types.BrainConfig
	orch      *pipeline.Orchestrator
	pipe      *pipeline.Pipeline
	memStore  *storage.SimpleMemoryStore
	logger    *slog.Logger
	startedAt time.Time
	codec     *storage.ZstdCodec
}

type sessionRecord struct {
	ID          string `json:"id"`
	TenantID    string `json:"tenant_id"`
	Principal   string `json:"principal"`
	Role        string `json:"role"`
	Query       string `json:"query"`
	Response    string `json:"response,omitempty"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
	CompletedAt string `json:"completed_at,omitempty"`
	LatencyMS   int64  `json:"latency_ms,omitempty"`
}

type auditRecord struct {
	Action      string         `json:"action"`
	Details     map[string]any `json:"details"`
	Hash        string         `json:"hash"`
	PrevHash    string         `json:"prev_hash"`
	PrincipalID string         `json:"principal_id"`
	Role        string         `json:"role"`
	TenantID    string         `json:"tenant_id"`
	Timestamp   string         `json:"timestamp"`
}

type persistedMemoryEntry struct {
	SessionID string          `json:"session_id"`
	Role      string          `json:"role"`
	Content   string          `json:"content"`
	Timestamp time.Time       `json:"timestamp"`
	Data      json.RawMessage `json:"data"`
}

type memorySearchResult struct {
	SignalID  string         `json:"signal_id"`
	Module    *types.ModuleID `json:"module,omitempty"`
	TenantID  string         `json:"tenant_id"`
	SessionID string         `json:"session_id"`
	Timestamp string         `json:"timestamp"`
	Data      map[string]any `json:"data"`
	Compressed bool         `json:"compressed"`
	Path      string         `json:"path,omitempty"`
}

func newBackendAPI(
	cfg types.BrainConfig,
	orch *pipeline.Orchestrator,
	pipe *pipeline.Pipeline,
	memStore *storage.SimpleMemoryStore,
	logger *slog.Logger,
	startedAt time.Time,
) *backendAPI {
	codec, _ := storage.NewZstdCodec()
	return &backendAPI{
		cfg:       cfg,
		orch:      orch,
		pipe:      pipe,
		memStore:  memStore,
		logger:    logger,
		startedAt: startedAt,
		codec:     codec,
	}
}

func (a *backendAPI) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/health", a.handleAPIHealth)
	mux.HandleFunc("/api/tenants", a.handleTenants)
	mux.HandleFunc("/api/sessions", a.handleSessions)
	mux.HandleFunc("/api/sessions/", a.handleSessionByID)
	mux.HandleFunc("/api/reports", a.handleReports)
	mux.HandleFunc("/api/reports/", a.handleReportByName)
	mux.HandleFunc("/api/memory/search", a.handleMemorySearch)
	mux.HandleFunc("/api/memory/stats", a.handleMemoryStats)
	mux.HandleFunc("/api/audit", a.handleAudit)
	mux.HandleFunc("/api/system/metrics", a.handleSystemMetrics)
	mux.HandleFunc("/api/modules/health", a.handleModulesHealth)
	mux.HandleFunc("/api/modules/", a.handleModuleByID)
	mux.HandleFunc("/mcp/health", a.handleMCPHealth)
	mux.HandleFunc("/mcp/invoke-history", a.handleMCPInvokeHistory)
	mux.HandleFunc("/mcp/tenants", a.handleMCPTenants)
	mux.HandleFunc("/mcp/rate-limits", a.handleMCPRateLimits)
}

func persistSessionRecord(record sessionRecord) error {
	if err := os.MkdirAll(filepath.Dir(sessionLogPath), 0o755); err != nil {
		return err
	}

	file, err := os.OpenFile(sessionLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()

	payload, err := json.Marshal(record)
	if err != nil {
		return err
	}

	_, err = file.Write(append(payload, '\n'))
	return err
}

func (a *backendAPI) handleAPIHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"modules": a.orch.ModuleIDs(),
		"health":  a.orch.ModuleHealth(),
		"pending": a.pipe.PendingCount(),
		"time":    time.Now().UTC(),
	})
}

func (a *backendAPI) handleTenants(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	tenants := a.collectTenants()
	writeJSON(w, http.StatusOK, tenants)
}

func (a *backendAPI) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
	sessions := a.readSessions()
	if tenantID != "" {
		filtered := make([]sessionRecord, 0, len(sessions))
		for _, session := range sessions {
			if session.TenantID == tenantID {
				filtered = append(filtered, session)
			}
		}
		sessions = filtered
	}

	writeJSON(w, http.StatusOK, sessions)
}

func (a *backendAPI) handleSessionByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessionID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/sessions/"))
	if sessionID == "" {
		http.Error(w, "session id is required", http.StatusBadRequest)
		return
	}

	for _, session := range a.readSessions() {
		if session.ID == sessionID {
			writeJSON(w, http.StatusOK, session)
			return
		}
	}

	http.Error(w, "session not found", http.StatusNotFound)
}

func (a *backendAPI) handleReports(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
	reports, err := a.readReports()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if tenantID != "" {
		filtered := make([]map[string]any, 0, len(reports))
		for _, report := range reports {
			if report["tenant_id"] == tenantID {
				filtered = append(filtered, report)
			}
		}
		reports = filtered
	}

	writeJSON(w, http.StatusOK, reports)
}

func (a *backendAPI) handleReportByName(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	pathPart := strings.TrimPrefix(r.URL.Path, "/api/reports/")
	if pathPart == "" {
		http.Error(w, "report name is required", http.StatusBadRequest)
		return
	}

	isDownload := strings.HasSuffix(pathPart, "/download")
	filename := strings.TrimSuffix(pathPart, "/download")
	filename = filepath.Base(filename)
	fullPath := filepath.Join(reportDir, filename)

	content, err := os.ReadFile(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "report not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if isDownload {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(content)
		return
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	tenantID, sessionID := parseReportFilename(filename)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         strings.TrimSuffix(filename, filepath.Ext(filename)),
		"session_id": sessionID,
		"tenant_id":  tenantID,
		"filename":   filename,
		"created_at": info.ModTime().UTC().Format(time.RFC3339),
		"size":       info.Size(),
		"content":    string(content),
	})
}

func (a *backendAPI) handleMemorySearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Query     string `json:"query"`
		TenantID  string `json:"tenant_id"`
		SessionID string `json:"session_id"`
		Limit     int    `json:"limit"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	results, err := a.searchMemoryEntries(req.Query, req.TenantID, req.SessionID, req.Limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, results)
}

func (a *backendAPI) handleMemoryStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	localStats, globalStats, err := a.memoryStats()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"local_memory":  localStats,
		"global_memory": globalStats,
	})
}

func (a *backendAPI) handleAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		TenantID string `json:"tenant_id"`
		Principal string `json:"principal"`
		Action   string `json:"action"`
		Result   string `json:"result"`
		Limit    int    `json:"limit"`
		Offset   int    `json:"offset"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	events := a.readAuditEvents()
	filtered := make([]map[string]any, 0, len(events))
	for _, event := range events {
		if req.TenantID != "" && event.TenantID != req.TenantID {
			continue
		}
		if req.Principal != "" && event.PrincipalID != req.Principal {
			continue
		}
		if req.Action != "" && event.Action != req.Action {
			continue
		}

		result := auditResult(event)
		if req.Result != "" && result != req.Result {
			continue
		}

		filtered = append(filtered, map[string]any{
			"id":        event.Hash,
			"timestamp": event.Timestamp,
			"tenant_id": event.TenantID,
			"tenant":    event.TenantID,
			"principal": event.PrincipalID,
			"action":    event.Action,
			"query":     firstNonEmpty(stringValue(event.Details["query"]), stringValue(event.Details["tool"])),
			"result":    result,
			"details":   stringifyDetails(event.Details),
		})
	}

	total := len(filtered)
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > len(filtered) {
		offset = len(filtered)
	}
	end := offset + limit
	if end > len(filtered) {
		end = len(filtered)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"events": filtered[offset:end],
		"total":  total,
	})
}

func (a *backendAPI) handleSystemMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	memStats := runtime.MemStats{}
	runtime.ReadMemStats(&memStats)

	recentRequests := 0
	windowStart := time.Now().Add(-1 * time.Minute)
	for _, event := range a.readAuditEvents() {
		ts, err := time.Parse(time.RFC3339Nano, event.Timestamp)
		if err != nil {
			continue
		}
		if ts.After(windowStart) {
			recentRequests++
		}
	}

	dataDirSize := dirSize("data")
	sysMem := float64(memStats.Sys)
	memoryPercent := 0.0
	if sysMem > 0 {
		memoryPercent = (float64(memStats.Alloc) / sysMem) * 100
	}

	diskPercent := math.Min(100, float64(dataDirSize)/(50*1024*1024)*100)
	cpuPercent := math.Min(100, float64(a.pipe.PendingCount()*25+recentRequests*7+runtime.NumGoroutine()/2))
	networkMbps := math.Round((float64(recentRequests)*0.35)*100) / 100

	writeJSON(w, http.StatusOK, map[string]any{
		"cpu_percent":    cpuPercent,
		"memory_percent": memoryPercent,
		"disk_percent":   diskPercent,
		"network_mbps":   networkMbps,
		"uptime_seconds": int(time.Since(a.startedAt).Seconds()),
	})
}

func (a *backendAPI) handleModulesHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	writeJSON(w, http.StatusOK, a.moduleHealthList())
}

func (a *backendAPI) handleModuleByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	moduleID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/modules/"))
	if moduleID == "" || moduleID == "health" {
		http.Error(w, "module id is required", http.StatusBadRequest)
		return
	}

	for _, module := range a.moduleHealthList() {
		if module["module_id"] == moduleID {
			writeJSON(w, http.StatusOK, module)
			return
		}
	}

	http.Error(w, "module not found", http.StatusNotFound)
}

func (a *backendAPI) handleMCPHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ready := true
	for _, ok := range a.orch.ModuleHealth() {
		if !ok {
			ready = false
			break
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"server":    ternaryStatus(ready, "healthy", "warning"),
		"auth":      "healthy",
		"rateLimit": "healthy",
	})
}

func (a *backendAPI) handleMCPInvokeHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	records := make([]map[string]any, 0)
	for _, event := range a.readAuditEvents() {
		tool := stringValue(event.Details["tool"])
		if tool == "" {
			continue
		}
		status := auditResult(event)
		records = append(records, map[string]any{
			"id":        event.Hash,
			"tool":      tool,
			"principal": event.PrincipalID,
			"timestamp": event.Timestamp,
			"status":    status,
			"latency":   0,
		})
	}

	writeJSON(w, http.StatusOK, records)
}

func (a *backendAPI) handleMCPTenants(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	tenantCounts := make(map[string]int)
	lastSeen := make(map[string]time.Time)
	for _, event := range a.readAuditEvents() {
		if !strings.HasPrefix(event.Action, "tool.") && !strings.HasSuffix(event.Action, ".list") && event.Action != "rate.limit" {
			continue
		}
		tenantID := firstNonEmpty(event.TenantID, "default")
		tenantCounts[tenantID]++
		if ts, err := time.Parse(time.RFC3339Nano, event.Timestamp); err == nil && ts.After(lastSeen[tenantID]) {
			lastSeen[tenantID] = ts
		}
	}

	tenants := make([]map[string]any, 0, len(tenantCounts))
	for _, tenant := range a.collectTenants() {
		last := lastSeen[tenant.ID]
		status := "inactive"
		if !last.IsZero() && last.After(time.Now().Add(-24*time.Hour)) {
			status = "active"
		}
		tenants = append(tenants, map[string]any{
			"id":       tenant.ID,
			"name":     tenant.Name,
			"status":   status,
			"requests": tenantCounts[tenant.ID],
		})
	}

	writeJSON(w, http.StatusOK, tenants)
}

func (a *backendAPI) handleMCPRateLimits(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	limit := a.cfg.RateLimitPerMinute
	if limit <= 0 {
		limit = 60
	}

	windowStart := time.Now().UTC().Truncate(time.Minute)
	usedByTenant := make(map[string]int)
	for _, event := range a.readAuditEvents() {
		ts, err := time.Parse(time.RFC3339Nano, event.Timestamp)
		if err != nil {
			continue
		}
		if ts.UTC().Before(windowStart) {
			continue
		}
		if stringValue(event.Details["tool"]) == "" {
			continue
		}
		usedByTenant[firstNonEmpty(event.TenantID, "default")]++
	}

	reset := windowStart.Add(time.Minute).Format(time.RFC3339)
	limits := make([]map[string]any, 0)
	for _, tenant := range a.collectTenants() {
		limits = append(limits, map[string]any{
			"tenant": tenant.ID,
			"limit":  limit,
			"used":   usedByTenant[tenant.ID],
			"reset":  reset,
		})
	}

	writeJSON(w, http.StatusOK, limits)
}

func (a *backendAPI) collectTenants() []struct{ ID, Name string } {
	seen := map[string]struct{}{}
	tenantIDs := make([]string, 0)

	addTenant := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		tenantIDs = append(tenantIDs, value)
	}

	for _, session := range a.readSessions() {
		addTenant(session.TenantID)
	}

	for _, event := range a.readAuditEvents() {
		addTenant(event.TenantID)
	}

	files, _ := filepath.Glob(filepath.Join(reportDir, "*.txt"))
	for _, path := range files {
		tenantID, _ := parseReportFilename(filepath.Base(path))
		addTenant(tenantID)
	}

	if len(tenantIDs) == 0 {
		addTenant("default")
	}

	sort.Strings(tenantIDs)
	tenants := make([]struct{ ID, Name string }, 0, len(tenantIDs))
	for _, tenantID := range tenantIDs {
		tenants = append(tenants, struct{ ID, Name string }{ID: tenantID, Name: tenantID})
	}
	return tenants
}

func (a *backendAPI) readSessions() []sessionRecord {
	records := make([]sessionRecord, 0)
	seen := make(map[string]struct{})

	if file, err := os.Open(sessionLogPath); err == nil {
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			var record sessionRecord
			if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
				continue
			}
			if record.ID == "" {
				continue
			}
			if _, ok := seen[record.ID]; ok {
				continue
			}
			seen[record.ID] = struct{}{}
			records = append(records, record)
		}
	}

	for _, report := range a.sessionFallbacksFromReports() {
		if _, ok := seen[report.ID]; ok {
			continue
		}
		seen[report.ID] = struct{}{}
		records = append(records, report)
	}

	sort.Slice(records, func(i, j int) bool {
		return records[i].CreatedAt > records[j].CreatedAt
	})
	return records
}

func (a *backendAPI) sessionFallbacksFromReports() []sessionRecord {
	files, err := filepath.Glob(filepath.Join(reportDir, "*.txt"))
	if err != nil {
		return nil
	}

	fallbacks := make([]sessionRecord, 0, len(files))
	for _, path := range files {
		name := filepath.Base(path)
		if name == "latest-report.txt" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		content, _ := os.ReadFile(path)
		tenantID, sessionID := parseReportFilename(name)
		fallbacks = append(fallbacks, sessionRecord{
			ID:        sessionID,
			TenantID:  tenantID,
			Principal: "unknown",
			Role:      "assistant",
			Query:     "Legacy session loaded from persisted report.",
			Response:  string(content),
			Status:    "completed",
			CreatedAt: info.ModTime().UTC().Format(time.RFC3339),
		})
	}

	return fallbacks
}

func (a *backendAPI) readReports() ([]map[string]any, error) {
	files, err := filepath.Glob(filepath.Join(reportDir, "*.txt"))
	if err != nil {
		return nil, err
	}

	reports := make([]map[string]any, 0, len(files))
	for _, path := range files {
		name := filepath.Base(path)
		if name == "latest-report.txt" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		tenantID, sessionID := parseReportFilename(name)
		reports = append(reports, map[string]any{
			"id":         strings.TrimSuffix(name, filepath.Ext(name)),
			"session_id": sessionID,
			"tenant_id":  tenantID,
			"filename":   name,
			"created_at": info.ModTime().UTC().Format(time.RFC3339),
			"size":       info.Size(),
		})
	}

	sort.Slice(reports, func(i, j int) bool {
		return reports[i]["created_at"].(string) > reports[j]["created_at"].(string)
	})
	return reports, nil
}

func (a *backendAPI) readAuditEvents() []auditRecord {
	path := filepath.Join(a.cfg.AuditDir, "audit.log")
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	events := make([]auditRecord, 0)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var event auditRecord
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			continue
		}
		events = append(events, event)
	}

	sort.Slice(events, func(i, j int) bool { return events[i].Timestamp > events[j].Timestamp })
	return events
}

func (a *backendAPI) searchMemoryEntries(query, tenantID, sessionID string, limit int) ([]memorySearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return []memorySearchResult{}, nil
	}
	if limit <= 0 {
		limit = 20
	}

	queryLower := strings.ToLower(strings.TrimSpace(query))
	results := make([]memorySearchResult, 0)

	globalFiles, _ := filepath.Glob(filepath.Join(a.cfg.MemoryDir, "*.zst"))
	for _, path := range globalFiles {
		if filepath.Base(path) == "system.zst" {
			continue
		}
		entries, err := a.readPersistedMemoryEntries(path)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			entryTenant, entrySession := splitScopedSessionID(entry.SessionID)
			if tenantID != "" && tenantID != entryTenant {
				continue
			}
			if sessionID != "" && sessionID != entrySession {
				continue
			}
			content := strings.ToLower(entry.Content)
			if !strings.Contains(content, queryLower) {
				continue
			}
			results = append(results, memorySearchResult{
				SignalID:  entrySession,
				TenantID:  entryTenant,
				SessionID: entrySession,
				Timestamp: entry.Timestamp.UTC().Format(time.RFC3339),
				Data: map[string]any{
					"role":    entry.Role,
					"content": entry.Content,
				},
				Compressed: true,
				Path:       path,
			})
		}
	}

	cortexFiles, _ := filepath.Glob(filepath.Join(a.cfg.MemoryDir, "cortex", "*", "*.zstd"))
	for _, path := range cortexFiles {
		raw, err := a.readCompressedText(path)
		if err != nil {
			continue
		}
		if !strings.Contains(strings.ToLower(raw), queryLower) {
			continue
		}
		moduleID := types.ModuleID(filepath.Base(filepath.Dir(path)))
		signalID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		results = append(results, memorySearchResult{
			SignalID:  signalID,
			Module:    &moduleID,
			TenantID:  firstNonEmpty(tenantID, "default"),
			SessionID: signalID,
			Timestamp: fileTimestamp(path),
			Data: map[string]any{
				"summary": truncateText(raw, 280),
			},
			Compressed: true,
			Path:       path,
		})
	}

	sort.Slice(results, func(i, j int) bool { return results[i].Timestamp > results[j].Timestamp })
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

func (a *backendAPI) memoryStats() (map[string]map[string]any, map[string]any, error) {
	localStats := make(map[string]map[string]any)
	globalFiles, _ := filepath.Glob(filepath.Join(a.cfg.MemoryDir, "*.zst"))
	totalSessions := 0
	totalEntries := 0
	tenants := make(map[string]struct{})
	lastSync := ""

	for _, path := range globalFiles {
		if filepath.Base(path) == "system.zst" {
			continue
		}
		entries, err := a.readPersistedMemoryEntries(path)
		if err != nil || len(entries) == 0 {
			continue
		}
		totalSessions++
		totalEntries += len(entries)
		tenantID, _ := splitScopedSessionID(entries[0].SessionID)
		tenants[tenantID] = struct{}{}
		ts := entries[len(entries)-1].Timestamp.UTC().Format(time.RFC3339)
		if ts > lastSync {
			lastSync = ts
		}
	}

	moduleDirs, _ := filepath.Glob(filepath.Join(a.cfg.MemoryDir, "cortex", "*"))
	for _, moduleDir := range moduleDirs {
		moduleName := filepath.Base(moduleDir)
		files, _ := filepath.Glob(filepath.Join(moduleDir, "*.zstd"))
		lastSignal := ""
		lastSignalTime := time.Time{}
		for _, path := range files {
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			if info.ModTime().After(lastSignalTime) {
				lastSignalTime = info.ModTime()
				lastSignal = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			}
		}
		localStats[moduleName] = map[string]any{
			"entries":     len(files),
			"last_signal": lastSignal,
		}
	}

	globalStats := map[string]any{
		"total_sessions": totalSessions,
		"total_entries":  totalEntries,
		"tenants":        len(tenants),
		"last_sync":      lastSync,
	}
	return localStats, globalStats, nil
}

func (a *backendAPI) moduleHealthList() []map[string]any {
	healthMap := a.orch.ModuleHealth()
	modules := make([]map[string]any, 0, len(healthMap))
	for _, moduleID := range a.orch.ModuleIDs() {
		path := filepath.Join(a.cfg.MemoryDir, "cortex", string(moduleID))
		files, _ := filepath.Glob(filepath.Join(path, "*.zstd"))
		latestPath := latestFile(files)
		raw := ""
		if latestPath != "" {
			raw, _ = a.readCompressedText(latestPath)
		}
		health := "healthy"
		if !healthMap[moduleID] {
			health = "critical"
		}
		modules = append(modules, map[string]any{
			"module_id":       string(moduleID),
			"name":            strings.Title(string(moduleID)),
			"health":          health,
			"confidence":      ternaryFloat(health == "healthy", 0.86, 0.42),
			"latency_ms":      0,
			"risk":            ternaryRisk(health == "healthy"),
			"summary":         truncateText(firstNonEmpty(raw, "No persisted module output available yet."), 220),
			"full_report":     raw,
			"output":          raw,
			"signal_id":       strings.TrimSuffix(filepath.Base(latestPath), filepath.Ext(latestPath)),
			"uptime_percent":  ternaryFloat(health == "healthy", 100, 0),
			"total_requests":  len(files),
			"failed_requests": ternaryInt(health == "healthy", 0, 1),
		})
	}

	return modules
}

func (a *backendAPI) readPersistedMemoryEntries(path string) ([]persistedMemoryEntry, error) {
	raw, err := a.readCompressedBytes(path)
	if err != nil {
		return nil, err
	}

	var entries []persistedMemoryEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func (a *backendAPI) readCompressedText(path string) (string, error) {
	raw, err := a.readCompressedBytes(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func (a *backendAPI) readCompressedBytes(path string) ([]byte, error) {
	if a.codec == nil {
		return os.ReadFile(path)
	}
	compressed, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(path, ".zst") || strings.HasSuffix(path, ".zstd") {
		return a.codec.Decompress(compressed)
	}
	return compressed, nil
}

func parseReportFilename(filename string) (tenantID string, sessionID string) {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	parts := strings.SplitN(base, "__", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "default", base
}

func splitScopedSessionID(value string) (tenantID string, sessionID string) {
	parts := strings.SplitN(value, "::", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "default", value
}

func stringifyDetails(details map[string]any) string {
	if len(details) == 0 {
		return ""
	}
	payload, err := json.Marshal(details)
	if err != nil {
		return ""
	}
	return string(payload)
}

func auditResult(event auditRecord) string {
	if event.Action == "rate.limit" {
		return "failure"
	}
	return "success"
}

func stringValue(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	default:
		return ""
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func truncateText(value string, max int) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r", ""))
	value = strings.Join(strings.Fields(value), " ")
	if len(value) <= max || max <= 0 {
		return value
	}
	return value[:max] + "..."
}

func latestFile(files []string) string {
	type item struct {
		path string
		time time.Time
	}
	latest := item{}
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.ModTime().After(latest.time) {
			latest = item{path: path, time: info.ModTime()}
		}
	}
	return latest.path
}

func fileTimestamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return time.Now().UTC().Format(time.RFC3339)
	}
	return info.ModTime().UTC().Format(time.RFC3339)
}

func dirSize(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}

func ternaryStatus(condition bool, whenTrue, whenFalse string) string {
	if condition {
		return whenTrue
	}
	return whenFalse
}

func ternaryFloat(condition bool, whenTrue, whenFalse float64) float64 {
	if condition {
		return whenTrue
	}
	return whenFalse
}

func ternaryInt(condition bool, whenTrue, whenFalse int) int {
	if condition {
		return whenTrue
	}
	return whenFalse
}

func ternaryRisk(healthy bool) string {
	if healthy {
		return "low"
	}
	return "critical"
}
