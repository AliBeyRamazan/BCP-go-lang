package core_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"brain/core"
	"brain/pkg/types"
)

type mockModule struct {
	id          types.ModuleID
	healthy     bool
	output      string
	confidence  float64
	delay       time.Duration
	shouldError bool
	callCount   int64
}

func (m *mockModule) ID() types.ModuleID { return m.id }
func (m *mockModule) Health() bool       { return m.healthy }
func (m *mockModule) Reset()             {}

func (m *mockModule) Process(ctx context.Context, signal types.Signal) types.ModuleResult {
	atomic.AddInt64(&m.callCount, 1)

	if m.delay > 0 {
		select {
		case <-time.After(m.delay):
		case <-ctx.Done():
			return types.ModuleResult{
				ModuleID: m.id,
				Signal:   signal,
				Error:    ctx.Err(),
				Done:     true,
			}
		}
	}

	if m.shouldError {
		return types.ModuleResult{
			ModuleID: m.id,
			Signal:   signal,
			Error:    errors.New("mock module error"),
			Done:     true,
		}
	}

	return types.ModuleResult{
		ModuleID:   m.id,
		Signal:     signal,
		Output:     m.output,
		Confidence: m.confidence,
		Done:       true,
	}
}

func TestRouter_RegisterAndRoute(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := core.NewRouter(logger)

	mod := &mockModule{
		id:         types.Thinking,
		healthy:    true,
		output:     "test output",
		confidence: 0.9,
	}
	router.Register(mod)

	signal := types.Signal{
		ID:        "test-1",
		SessionID: "sess-1",
		Raw:       "hello world",
	}
	results, err := router.Route(context.Background(), signal)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	res, ok := results[types.Thinking]
	if !ok {
		t.Fatal("thinking cortex result missing")
	}
	if res.Output != "test output" {
		t.Errorf("expected 'test output', got %q", res.Output)
	}
}

func TestRouter_ParallelExecution(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := core.NewRouter(logger)

	modules := []*mockModule{
		{id: types.Sensory, healthy: true, output: "a", confidence: 0.8, delay: 20 * time.Millisecond},
		{id: types.Thinking, healthy: true, output: "b", confidence: 0.9, delay: 50 * time.Millisecond},
		{id: types.Memory, healthy: true, output: "c", confidence: 0.85, delay: 30 * time.Millisecond},
	}

	for _, m := range modules {
		router.Register(m)
	}

	start := time.Now()
	results, err := router.Route(context.Background(), types.Signal{Raw: "parallel test"})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	if elapsed > 100*time.Millisecond {
		t.Errorf("parallel execution too slow: %v", elapsed)
	}
}

func TestIntegrator_FuseBasic(t *testing.T) {
	ig := core.NewIntegrator()

	signal := types.Signal{SessionID: "sess-1", Raw: "test query"}
	results := map[types.ModuleID]types.ModuleResult{
		types.Thinking: {
			ModuleID:   types.Thinking,
			Output:     "Final Answer",
			Confidence: 0.9,
			Done:       true,
		},
	}

	fusion, err := ig.Fuse(context.Background(), signal, results)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(fusion.Response, "Final Answer") {
		t.Errorf("expected report to contain 'Final Answer', got %q", fusion.Response)
	}
	if fusion.Confidence < 0.89 || fusion.Confidence > 0.91 {
		t.Errorf("expected confidence around 0.90, got %f", fusion.Confidence)
	}
}

func TestIntegrator_UsesMetaBrainSecondPass(t *testing.T) {
	ig := core.NewIntegratorWithMeta(core.NewMetaBrain(nil))

	signal := types.Signal{ID: "sig-meta", SessionID: "sess-1", Raw: "merge all module outputs"}
	results := map[types.ModuleID]types.ModuleResult{
		types.Thinking: {ModuleID: types.Thinking, Output: "Logical answer", Confidence: 0.9, Done: true},
		types.Memory:   {ModuleID: types.Memory, Output: "Relevant memory", Confidence: 0.8, Done: true},
	}

	fusion, err := ig.Fuse(context.Background(), signal, results)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fusion.InitialSynthesis == "" {
		t.Fatal("expected initial synthesis to be populated")
	}
	if fusion.Response == fusion.InitialSynthesis {
		t.Fatal("expected meta-brain second pass to alter the final response")
	}
	if fusion.ConflictPolicy == "" {
		t.Fatal("expected conflict policy metadata")
	}
	if !strings.Contains(fusion.Response, "Confidence Matrix") {
		t.Fatal("expected final report to include confidence matrix")
	}
	if !strings.Contains(fusion.Response, "Risk Matrix") {
		t.Fatal("expected final report to include risk matrix")
	}
	if !strings.Contains(fusion.Response, "Evidence Map") {
		t.Fatal("expected final report to include evidence map")
	}
}

func TestIntegrator_AugmentsDecisionWithCrossModuleSignals(t *testing.T) {
	ig := core.NewIntegrator()

	signal := types.Signal{ID: "sig-cross", SessionID: "sess-cross", Raw: "make a safe decision"}
	results := map[types.ModuleID]types.ModuleResult{
		types.Thinking: {
			ModuleID:   types.Thinking,
			Output:     "thinking report",
			Confidence: 0.90,
			Done:       true,
		},
		types.Memory: {
			ModuleID:   types.Memory,
			Output:     "memory report",
			Confidence: 0.82,
			Done:       true,
		},
		types.Regulation: {
			ModuleID:   types.Regulation,
			Output:     "regulation report",
			Confidence: 0.88,
			Metadata:   map[string]interface{}{"urgency_score": 0.20, "urgency_status": "Normal"},
			Done:       true,
		},
		types.Decision: {
			ModuleID:   types.Decision,
			Output:     "decision report",
			Confidence: 0.70,
			Metadata:   map[string]interface{}{"escalation_required": false},
			Done:       true,
		},
	}

	fusion, err := ig.Fuse(context.Background(), signal, results)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	decision := fusion.ModuleResults[types.Decision]
	if !strings.Contains(decision.Output, "Cross-Module Decision Review") {
		t.Fatal("expected decision output to include cross-module review")
	}
	scores, ok := decision.Metadata["cross_module_scores"].(map[string]float64)
	if !ok || scores["thinking_support"] == 0 {
		t.Fatal("expected cross-module score metadata")
	}
}
