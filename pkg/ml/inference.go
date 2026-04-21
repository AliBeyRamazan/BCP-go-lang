package ml

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"brain/pkg/types"
)

type InferenceEngine struct {
	mu             sync.RWMutex
	cache          map[string][]float32
	Endpoint       string
	Model          string
	Provider       string
	Client         *http.Client
	FallbackToHash bool
}

func NewInferenceEngine() *InferenceEngine {
	return &InferenceEngine{
		cache:          make(map[string][]float32),
		Provider:       "hash",
		FallbackToHash: true,
	}
}

func NewInferenceEngineWithConfig(cfg types.BrainConfig) *InferenceEngine {
	provider := strings.ToLower(strings.TrimSpace(cfg.EmbeddingProvider))
	if provider == "" {
		switch {
		case cfg.EmbeddingEndpoint != "":
			provider = "ollama"
		case cfg.ModelEndpoint != "":
			provider = "ollama"
		default:
			provider = "hash"
		}
	}

	endpoint := strings.TrimRight(cfg.EmbeddingEndpoint, "/")
	if endpoint == "" {
		endpoint = strings.TrimRight(cfg.ModelEndpoint, "/")
	}

	model := strings.TrimSpace(cfg.EmbeddingModel)
	if model == "" {
		model = "nomic-embed-text"
	}

	return &InferenceEngine{
		cache:          make(map[string][]float32),
		Endpoint:       endpoint,
		Model:          model,
		Provider:       provider,
		Client:         &http.Client{Timeout: resolveTimeout(cfg, 30*time.Second)},
		FallbackToHash: true,
	}
}

func (e *InferenceEngine) Embed(ctx context.Context, text string) ([]float32, error) {
	return e.EmbedWithDimension(ctx, text, 384)
}

func (e *InferenceEngine) EmbedWithDimension(ctx context.Context, text string, dim int) ([]float32, error) {
	if dim <= 0 {
		dim = 384
	}

	cacheKey := fmt.Sprintf("%s|%s|%d|%s", e.Provider, e.Model, dim, text)
	e.mu.RLock()
	if v, ok := e.cache[cacheKey]; ok {
		e.mu.RUnlock()
		return v, nil
	}
	e.mu.RUnlock()

	vec, err := e.embedViaProvider(ctx, text, dim)
	if err != nil && e.FallbackToHash {
		vec = hashEmbed(text, dim)
		err = nil
	}
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	e.cache[cacheKey] = vec
	e.mu.Unlock()
	return vec, nil
}

func (e *InferenceEngine) embedViaProvider(ctx context.Context, text string, dim int) ([]float32, error) {
	switch e.Provider {
	case "ollama":
		return e.embedViaOllama(ctx, text, dim)
	case "openai":
		return e.embedViaOpenAICompatible(ctx, text, dim)
	case "hash", "":
		return hashEmbed(text, dim), nil
	default:
		if e.Endpoint != "" {
			if vec, err := e.embedViaOllama(ctx, text, dim); err == nil {
				return vec, nil
			}
			if vec, err := e.embedViaOpenAICompatible(ctx, text, dim); err == nil {
				return vec, nil
			}
		}
		return nil, fmt.Errorf("embedding provider %q is not available", e.Provider)
	}
}

func (e *InferenceEngine) embedViaOllama(ctx context.Context, text string, dim int) ([]float32, error) {
	if e.Endpoint == "" {
		return nil, fmt.Errorf("embedding endpoint is not configured")
	}

	body, _ := json.Marshal(map[string]interface{}{
		"model": e.Model,
		"input": text,
	})

	for _, path := range []string{"/api/embed", "/api/embeddings"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.Endpoint+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := e.Client.Do(req)
		if err != nil {
			continue
		}

		if resp.StatusCode >= http.StatusBadRequest {
			resp.Body.Close()
			continue
		}

		raw, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			continue
		}

		var multi struct {
			Embeddings [][]float32 `json:"embeddings"`
		}
		if err := json.Unmarshal(raw, &multi); err == nil && len(multi.Embeddings) > 0 {
			return fitDimension(multi.Embeddings[0], dim), nil
		}

		var single struct {
			Embedding []float32 `json:"embedding"`
		}
		if err := json.Unmarshal(raw, &single); err == nil && len(single.Embedding) > 0 {
			return fitDimension(single.Embedding, dim), nil
		}
	}

	return nil, fmt.Errorf("ollama embedding request failed")
}

func (e *InferenceEngine) embedViaOpenAICompatible(ctx context.Context, text string, dim int) ([]float32, error) {
	if e.Endpoint == "" {
		return nil, fmt.Errorf("embedding endpoint is not configured")
	}

	body, _ := json.Marshal(map[string]interface{}{
		"model": e.Model,
		"input": text,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.Endpoint+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusBadRequest {
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("openai-compatible embeddings: status %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}

	var result struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if len(result.Data) == 0 || len(result.Data[0].Embedding) == 0 {
		return nil, fmt.Errorf("openai-compatible embeddings: empty response")
	}
	return fitDimension(result.Data[0].Embedding, dim), nil
}

func (e *InferenceEngine) CosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}

	var dot, normA, normB float64
	for i := 0; i < len(a); i++ {
		dot += float64(a[i] * b[i])
		normA += float64(a[i] * a[i])
		normB += float64(b[i] * b[i])
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return float32(dot / (math.Sqrt(normA) * math.Sqrt(normB)))
}

func fitDimension(vec []float32, dim int) []float32 {
	if len(vec) == 0 {
		return hashEmbed("", dim)
	}

	out := make([]float32, dim)
	for i, value := range vec {
		out[i%dim] += value
	}
	return normalize(out)
}

func hashEmbed(text string, dim int) []float32 {
	vec := make([]float32, dim)
	tokens := splitText(text)
	if len(tokens) == 0 {
		tokens = []string{"empty"}
	}

	for _, token := range tokens {
		addTokenEmbedding(vec, token, 1.0)
		if len(token) >= 3 {
			for i := 0; i <= len(token)-3; i++ {
				addTokenEmbedding(vec, token[i:i+3], 0.35)
			}
		}
	}
	return normalize(vec)
}

func normalize(vec []float32) []float32 {
	var norm float64
	for _, value := range vec {
		norm += float64(value * value)
	}
	if norm == 0 {
		vec[0] = 1
		norm = 1
	}

	scale := float32(math.Sqrt(norm))
	for i := range vec {
		vec[i] /= scale
	}
	return vec
}

func addTokenEmbedding(vec []float32, token string, weight float32) {
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(token))
	index := int(hasher.Sum32()) % len(vec)
	vec[index] += weight
}

func splitText(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
