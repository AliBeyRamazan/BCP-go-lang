package ml

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"brain/pkg/types"
)

func TestGeminiClientUsesOllamaEndpointWhenConfigured(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"response": "production-backed response",
		})
	}))
	defer server.Close()

	client := NewGeminiClientWithConfig(types.BrainConfig{
		ModelEndpoint:      server.URL,
		ModelName:          "llama3.1",
		GenerationProvider: "ollama",
	})

	got, err := client.Ask(context.Background(), "hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "production-backed response" {
		t.Fatalf("expected endpoint response, got %q", got)
	}
}

func TestInferenceEngineUsesEmbeddingEndpointWhenConfigured(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/embed":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"embeddings": [][]float32{{1, 2, 3, 4}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	engine := NewInferenceEngineWithConfig(types.BrainConfig{
		EmbeddingEndpoint: server.URL,
		EmbeddingModel:    "nomic-embed-text",
		EmbeddingProvider: "ollama",
	})

	vec, err := engine.EmbedWithDimension(context.Background(), "pipeline architecture", 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(vec) != 4 {
		t.Fatalf("expected 4-dim vector, got %d", len(vec))
	}

	var nonZero bool
	for _, value := range vec {
		if value != 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		t.Fatal("expected non-zero embedding from endpoint")
	}
}

func TestGeminiClientSimulationStillAvailableWithoutProviders(t *testing.T) {
	client := NewGeminiClientWithConfig(types.BrainConfig{})
	got, err := client.Ask(context.Background(), "Input: test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(got, "Offline simulation mode") && got == "" {
		t.Fatalf("expected simulation response, got %q", got)
	}
}
