package pipeline

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"brain/pkg/storage"
	"brain/pkg/types"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestPipelineSubmitTrackedReturnsMatchingFusion(t *testing.T) {
	cfg := types.BrainConfig{
		ProcessTimeout: 5 * time.Second,
		MemoryDir:      "./data/memory-test",
	}
	orch := NewOrchestrator(cfg, storage.NewSimpleMemoryStore(), testLogger())
	pipe := NewPipeline(orch, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	orch.Start(ctx)
	pipe.RunBackground(ctx)

	signal := types.Signal{
		ID:        "sig-pipeline-1",
		SessionID: "sess-pipeline-1",
		Raw:       "analyze this architecture and create a plan",
		Timestamp: time.Now(),
	}

	resultCh, errCh := pipe.SubmitTracked(signal)
	select {
	case result := <-resultCh:
		if result.SignalID != signal.ID {
			t.Fatalf("expected signal id %s, got %s", signal.ID, result.SignalID)
		}
		if result.SessionID != signal.SessionID {
			t.Fatalf("expected session id %s, got %s", signal.SessionID, result.SessionID)
		}
		if result.Response == "" {
			t.Fatal("expected non-empty response")
		}
	case err := <-errCh:
		t.Fatalf("unexpected pipeline error: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("pipeline timed out")
	}
}

func TestPipelineConcurrentTrackedRequestsStaySeparated(t *testing.T) {
	cfg := types.BrainConfig{
		ProcessTimeout: 5 * time.Second,
		MemoryDir:      "./data/memory-test",
	}
	orch := NewOrchestrator(cfg, storage.NewSimpleMemoryStore(), testLogger())
	pipe := NewPipeline(orch, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	orch.Start(ctx)
	pipe.RunBackground(ctx)

	signals := []types.Signal{
		{ID: "sig-a", SessionID: "sess-a", Raw: "build a plan for pipeline memory", Timestamp: time.Now()},
		{ID: "sig-b", SessionID: "sess-b", Raw: "critical error fix strategy now", Timestamp: time.Now()},
	}

	resultA, errA := pipe.SubmitTracked(signals[0])
	resultB, errB := pipe.SubmitTracked(signals[1])

	waitResult := func(resultCh <-chan types.FusionResult, errCh <-chan error) types.FusionResult {
		select {
		case result := <-resultCh:
			return result
		case err := <-errCh:
			t.Fatalf("unexpected pipeline error: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("pipeline timed out")
		}
		return types.FusionResult{}
	}

	gotA := waitResult(resultA, errA)
	gotB := waitResult(resultB, errB)

	if gotA.SignalID != signals[0].ID {
		t.Fatalf("expected first signal id %s, got %s", signals[0].ID, gotA.SignalID)
	}
	if gotB.SignalID != signals[1].ID {
		t.Fatalf("expected second signal id %s, got %s", signals[1].ID, gotB.SignalID)
	}
	if gotA.SessionID == gotB.SessionID && gotA.SignalID == gotB.SignalID {
		t.Fatal("expected separate tracked results")
	}
}

func TestPipelineCancelCleansPendingRequest(t *testing.T) {
	cfg := types.BrainConfig{
		ProcessTimeout: 5 * time.Second,
		MemoryDir:      "./data/memory-test",
	}
	orch := NewOrchestrator(cfg, storage.NewSimpleMemoryStore(), testLogger())
	pipe := NewPipeline(orch, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	orch.Start(ctx)
	pipe.RunBackground(ctx)

	signal := types.Signal{
		ID:        "sig-cancel",
		SessionID: "sess-cancel",
		Raw:       "cancel this request before it completes",
		Timestamp: time.Now(),
	}

	_, errCh := pipe.SubmitTracked(signal)
	pipe.Cancel(signal.ID, context.DeadlineExceeded)

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected cancellation error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected cancellation error")
	}

	if pipe.PendingCount() != 0 {
		t.Fatalf("expected no pending requests, got %d", pipe.PendingCount())
	}
}
