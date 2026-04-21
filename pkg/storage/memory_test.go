package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSimpleMemoryStoreRetrieveReturnsConversationWindow(t *testing.T) {
	store := NewSimpleMemoryStore()
	ctx := context.Background()

	_ = store.Store(ctx, "sess-1", "user", "hello")
	_ = store.Store(ctx, "sess-1", "assistant", "hi there")
	_ = store.Store(ctx, "sess-1", "user", "need a plan")

	got, err := store.Retrieve(ctx, "sess-1", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(got, "assistant: hi there") || !strings.Contains(got, "user: need a plan") {
		t.Fatalf("expected the last two entries, got %q", got)
	}
}

func TestSimpleMemoryStoreSearchRanksRelevantEntries(t *testing.T) {
	store := NewSimpleMemoryStore()
	ctx := context.Background()

	_ = store.Store(ctx, "sess-a", "assistant", "build a testing plan for the pipeline")
	_ = store.Store(ctx, "sess-b", "assistant", "discuss visual design choices")

	got, err := store.Search(ctx, "pipeline testing", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(got, "pipeline") {
		t.Fatalf("expected a relevant search result, got %q", got)
	}
}

func TestPersistentMemoryStoreReloadsFromDisk(t *testing.T) {
	baseDir := filepath.Join(t.TempDir(), "memory")
	store, err := NewPersistentMemoryStore(baseDir)
	if err != nil {
		t.Fatalf("unexpected init error: %v", err)
	}

	ctx := context.Background()
	if err := store.Store(ctx, "sess-persist", "user", "remember this architecture"); err != nil {
		t.Fatalf("unexpected store error: %v", err)
	}
	if err := store.Store(ctx, "sess-persist", "assistant", "I will keep this in disk backed memory"); err != nil {
		t.Fatalf("unexpected store error: %v", err)
	}

	reloaded, err := NewPersistentMemoryStore(baseDir)
	if err != nil {
		t.Fatalf("unexpected reload error: %v", err)
	}

	got, err := reloaded.Retrieve(ctx, "sess-persist", 2)
	if err != nil {
		t.Fatalf("unexpected retrieve error: %v", err)
	}
	if !strings.Contains(got, "user: remember this architecture") || !strings.Contains(got, "assistant: I will keep this in disk backed memory") {
		t.Fatalf("expected persisted entries after reload, got %q", got)
	}

	files, err := os.ReadDir(baseDir)
	if err != nil {
		t.Fatalf("unexpected dir read error: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("expected compressed memory files on disk")
	}
}

func TestSearchSkipsReportLikeContent(t *testing.T) {
	store := NewSimpleMemoryStore()
	ctx := context.Background()

	_ = store.Store(ctx, "sess-report", "assistant", "Central Meta-Brain Final Report\nConfidence Matrix:\n- pattern: confidence=0.80")
	_ = store.Store(ctx, "sess-fact", "assistant", "student received mixed law exam grades due to inconsistent preparation")

	got, err := store.Search(ctx, "law exam mixed grades", 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(strings.ToLower(got), "previous analytical report available") {
		t.Fatalf("expected report summary to be excluded, got %q", got)
	}
	if !strings.Contains(strings.ToLower(got), "mixed law exam grades") {
		t.Fatalf("expected factual memory result, got %q", got)
	}
}
