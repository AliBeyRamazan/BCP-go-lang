package types

import (
	"context"
	"regexp"
	"strings"
	"time"
)

type contextKey string

const tenantContextKey contextKey = "tenant_id"

var safeIdentifierPattern = regexp.MustCompile(`^[a-zA-Z0-9._:-]{1,128}$`)

// SignalType defines the modality of the incoming signal.
type SignalType string

const (
	SignalText   SignalType = "text"
	SignalImage  SignalType = "image"
	SignalAudio  SignalType = "audio"
	SignalSystem SignalType = "system"
)

// Signal is the core unit that moves through the pipeline.
type Signal struct {
	ID            string                 `json:"id"`
	SessionID     string                 `json:"session_id"`
	TenantID      string                 `json:"tenant_id,omitempty"`
	PrincipalID   string                 `json:"principal_id,omitempty"`
	Role          string                 `json:"role,omitempty"`
	Type          SignalType             `json:"type"`
	Raw           string                 `json:"raw"`
	Tokens        []string               `json:"tokens"`
	Embeddings    []float32              `json:"embeddings"`
	Decomposition map[ModuleID]string    `json:"decomposition"`
	Metadata      map[string]interface{} `json:"metadata"`
	Timestamp     time.Time              `json:"timestamp"`
	Priority      int                    `json:"priority"`
	TraceID       string                 `json:"trace_id"`
}

// ModuleID names a cognitive cortex module.
type ModuleID string

const (
	Sensory    ModuleID = "sensory"
	Pattern    ModuleID = "pattern"
	Thinking   ModuleID = "thinking"
	Memory     ModuleID = "memory"
	Decision   ModuleID = "decision"
	Planning   ModuleID = "planning"
	Regulation ModuleID = "regulation"
)

// ModuleResult captures the output of a single cortex module.
type ModuleResult struct {
	ModuleID   ModuleID               `json:"module_id"`
	Signal     Signal                 `json:"signal"`
	Output     string                 `json:"output"`
	Confidence float64                `json:"confidence"`
	Latency    time.Duration          `json:"latency"`
	Metadata   map[string]interface{} `json:"metadata"`
	Error      error                  `json:"error,omitempty"`
	Done       bool                   `json:"done"`
}

// Module is implemented by every cortex module.
type Module interface {
	ID() ModuleID
	Process(ctx context.Context, signal Signal) ModuleResult
	Health() bool
	Reset()
}

// FusionResult is the integrated result returned to the caller.
type FusionResult struct {
	SignalID         string                    `json:"signal_id"`
	SessionID        string                    `json:"session_id"`
	TenantID         string                    `json:"tenant_id,omitempty"`
	PrincipalID      string                    `json:"principal_id,omitempty"`
	Response         string                    `json:"response"`
	InitialSynthesis string                    `json:"initial_synthesis,omitempty"`
	MetaSynthesis    string                    `json:"meta_synthesis,omitempty"`
	ConflictPolicy   string                    `json:"conflict_policy,omitempty"`
	Confidence       float64                   `json:"confidence"`
	ModuleResults    map[ModuleID]ModuleResult `json:"module_results"`
	Plan             []PlanStep                `json:"plan,omitempty"`
	TotalLatency     time.Duration             `json:"total_latency"`
	Timestamp        time.Time                 `json:"timestamp"`
}

// PlanStep is an extracted actionable step from the planning cortex.
type PlanStep struct {
	Index       int    `json:"index"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

// MemoryStore is the global memory interface used across the system.
type MemoryStore interface {
	Store(ctx context.Context, sessionID, role, content string) error
	Retrieve(ctx context.Context, sessionID string, limit int) (string, error)
	Search(ctx context.Context, query string, topK int) (string, error)
}

// MCPClient defines a generic tool-execution client interface.
type MCPClient interface {
	Execute(ctx context.Context, tool string, args map[string]interface{}) (string, error)
	ListTools(ctx context.Context) ([]string, error)
}

// BrainConfig holds runtime configuration for the system.
type BrainConfig struct {
	ModelEndpoint         string
	ModelName             string
	GeminiAPIKey          string
	GenerationProvider    string
	GenerationTemperature float64
	GenerationTopP        float64
	GenerationMaxTokens   int
	EmbeddingEndpoint     string
	EmbeddingModel        string
	EmbeddingProvider     string
	HTTPTimeout           time.Duration
	MemoryDir             string
	ProcessTimeout        time.Duration
	MaxRetries            int
	MCPAPIKeys            []string
	AuditDir              string
	MaxInputBytes         int64
	MaxSessionIDLength    int
	RateLimitPerMinute    int
}

func WithTenant(ctx context.Context, tenantID string) context.Context {
	if tenantID == "" {
		return ctx
	}
	return context.WithValue(ctx, tenantContextKey, tenantID)
}

func TenantFromContext(ctx context.Context) string {
	value, _ := ctx.Value(tenantContextKey).(string)
	return value
}

func NormalizeIdentifier(value, fallback string, maxLen int) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	if maxLen > 0 && len(value) > maxLen {
		value = value[:maxLen]
	}
	if safeIdentifierPattern.MatchString(value) {
		return value
	}
	return fallback
}
