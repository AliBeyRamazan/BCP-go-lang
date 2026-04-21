package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"brain/mcp"
	"brain/pipeline"
	"brain/pkg/storage"
	"brain/pkg/types"
)

func main() {
	loadLocalEnv(".env.local")
	startedAt := time.Now().UTC()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	cfg := types.BrainConfig{
		ModelName:             envOrDefault("MODEL_NAME", "llama3.1"),
		ModelEndpoint:         envOrDefault("MODEL_ENDPOINT", "http://localhost:11434"),
		GeminiAPIKey:          os.Getenv("GEMINI_API_KEY"),
		GenerationProvider:    envOrDefault("GENERATION_PROVIDER", ""),
		GenerationTemperature: envFloatOrDefault("GENERATION_TEMPERATURE", 0.25),
		GenerationTopP:        envFloatOrDefault("GENERATION_TOP_P", 0.92),
		GenerationMaxTokens:   envIntOrDefault("GENERATION_MAX_TOKENS", 1024),
		EmbeddingEndpoint:     envOrDefault("EMBEDDING_ENDPOINT", ""),
		EmbeddingModel:        envOrDefault("EMBEDDING_MODEL", "nomic-embed-text"),
		EmbeddingProvider:     envOrDefault("EMBEDDING_PROVIDER", ""),
		HTTPTimeout:           envDurationOrDefault("ML_HTTP_TIMEOUT", 45*time.Second),
		ProcessTimeout:        60 * time.Second,
		MemoryDir:             "./data/memory",
		MCPAPIKeys:            envList("MCP_API_KEYS"),
		AuditDir:              envOrDefault("AUDIT_DIR", "./data/audit"),
		MaxInputBytes:         int64(envIntOrDefault("MAX_INPUT_BYTES", 32<<10)),
		MaxSessionIDLength:    envIntOrDefault("MAX_SESSION_ID_LENGTH", 64),
		RateLimitPerMinute:    envIntOrDefault("RATE_LIMIT_PER_MINUTE", 60),
	}

	memStore, err := storage.NewPersistentMemoryStore(cfg.MemoryDir)
	if err != nil {
		logger.Error("failed to initialize persistent memory store", "error", err)
		os.Exit(1)
	}
	orch := pipeline.NewOrchestrator(cfg, memStore, logger)
	pipe := pipeline.NewPipeline(orch, logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	orch.Start(ctx)
	pipe.RunBackground(ctx)

	mux := http.NewServeMux()

	mux.HandleFunc("/api/chat", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Message   string `json:"message"`
			SessionID string `json:"session_id"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, cfg.MaxInputBytes)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		req.Message = strings.TrimSpace(req.Message)
		req.SessionID = types.NormalizeIdentifier(req.SessionID, "default", cfg.MaxSessionIDLength)
		if req.Message == "" {
			http.Error(w, "message is required", http.StatusBadRequest)
			return
		}

		signal := types.Signal{
			ID:          fmt.Sprintf("sig-%d", time.Now().UnixNano()),
			SessionID:   req.SessionID,
			TenantID:    strings.TrimSpace(r.Header.Get("X-Tenant-ID")),
			PrincipalID: strings.TrimSpace(r.Header.Get("X-Principal-ID")),
			Role:        strings.TrimSpace(r.Header.Get("X-Role")),
			Raw:         req.Message,
			Timestamp:   time.Now(),
		}
		if signal.TenantID == "" {
			signal.TenantID = "default"
		}
		signal.PrincipalID = types.NormalizeIdentifier(signal.PrincipalID, "anonymous", cfg.MaxSessionIDLength)
		if signal.Role == "" {
			signal.Role = "assistant"
		}

		resultCh, errCh := pipe.SubmitTracked(signal)

		select {
		case fusion, ok := <-resultCh:
			if !ok {
				http.Error(w, "pipeline result channel closed", http.StatusInternalServerError)
				return
			}
			_ = persistSessionRecord(sessionRecord{
				ID:          signal.SessionID,
				TenantID:    signal.TenantID,
				Principal:   signal.PrincipalID,
				Role:        signal.Role,
				Query:       req.Message,
				Response:    fusion.Response,
				Status:      "completed",
				CreatedAt:   signal.Timestamp.UTC().Format(time.RFC3339),
				CompletedAt: fusion.Timestamp.UTC().Format(time.RFC3339),
				LatencyMS:   fusion.TotalLatency.Milliseconds(),
			})
			if written, err := writeTextReports(signal, fusion, cfg.MaxSessionIDLength); err != nil {
				logger.Warn("failed to persist text reports", "signal_id", signal.ID, "session_id", signal.SessionID, "error", err)
			} else {
				logger.Debug("persisted text reports", "signal_id", signal.ID, "paths", written)
			}
			if wantsTextReport(r) {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(fusion.Response))
				return
			}
			json.NewEncoder(w).Encode(fusion)
		case err, ok := <-errCh:
			if !ok {
				http.Error(w, "pipeline error channel closed", http.StatusInternalServerError)
				return
			}
			_ = persistSessionRecord(sessionRecord{
				ID:        signal.SessionID,
				TenantID:  signal.TenantID,
				Principal: signal.PrincipalID,
				Role:      signal.Role,
				Query:     req.Message,
				Status:    "failed",
				CreatedAt: signal.Timestamp.UTC().Format(time.RFC3339),
			})
			http.Error(w, err.Error(), http.StatusInternalServerError)
		case <-time.After(cfg.ProcessTimeout):
			pipe.Cancel(signal.ID, context.DeadlineExceeded)
			_ = persistSessionRecord(sessionRecord{
				ID:        signal.SessionID,
				TenantID:  signal.TenantID,
				Principal: signal.PrincipalID,
				Role:      signal.Role,
				Query:     req.Message,
				Status:    "failed",
				CreatedAt: signal.Timestamp.UTC().Format(time.RFC3339),
			})
			http.Error(w, "pipeline processing timeout", http.StatusGatewayTimeout)
		case <-r.Context().Done():
			pipe.Cancel(signal.ID, r.Context().Err())
			_ = persistSessionRecord(sessionRecord{
				ID:        signal.SessionID,
				TenantID:  signal.TenantID,
				Principal: signal.PrincipalID,
				Role:      signal.Role,
				Query:     req.Message,
				Status:    "failed",
				CreatedAt: signal.Timestamp.UTC().Format(time.RFC3339),
			})
			http.Error(w, "request canceled", http.StatusRequestTimeout)
		}
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"health": orch.ModuleHealth(),
			"time":   time.Now().UTC(),
		})
	})

	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		health := orch.ModuleHealth()
		ready := true
		for _, ok := range health {
			if !ok {
				ready = false
				break
			}
		}
		status := http.StatusOK
		if !ready {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, map[string]any{
			"ready":   ready,
			"modules": orch.ModuleIDs(),
			"health":  health,
			"pending": pipe.PendingCount(),
		})
	})

	mcpServer, err := mcp.NewServer(cfg, orch, pipe, memStore, logger)
	if err != nil {
		logger.Error("failed to initialize mcp server", "error", err)
		os.Exit(1)
	}
	mcpServer.Register(mux)
	newBackendAPI(cfg, orch, pipe, memStore, logger, startedAt).Register(mux)

	handler := withRecovery(logger, withSecurityHeaders(mux))
	server := &http.Server{
		Addr:              ":8080",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      75 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	logger.Info("Brain AI System ready on :8080")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("server terminated", "error", err)
		os.Exit(1)
	}
}

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envIntOrDefault(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envFloatOrDefault(key string, fallback float64) float64 {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func envDurationOrDefault(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envList(key string) []string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func withRecovery(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Error("panic recovered", "panic", rec, "path", r.URL.Path)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func wantsTextReport(r *http.Request) bool {
	format := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("format")))
	if format == "txt" || format == "text" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Response-Format")), "txt") {
		return true
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/plain")
}

func loadLocalEnv(path string) {
	content, err := os.ReadFile(path)
	if err != nil {
		return
	}

	lines := strings.Split(string(content), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		if key == "" || value == "" {
			continue
		}
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}
}
