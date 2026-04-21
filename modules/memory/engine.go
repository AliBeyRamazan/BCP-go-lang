package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"brain/pkg/ml"
	"brain/pkg/types"
)

type MemoryImportance int

const (
	ImportanceLow MemoryImportance = iota
	ImportanceMedium
	ImportanceHigh
	ImportanceCritical
)

type MemoryNode struct {
	Content    string
	Importance MemoryImportance
	LastAccess int64
}

type RAGConfig struct {
	ChunkSize     int `json:"chunk_size"`
	ChunkOverlap  int `json:"chunk_overlap"`
	RetrievalTopK int `json:"retrieval_top_k"`
	SessionWindow int `json:"session_window"`
}

type RerankConfig struct {
	Model              string  `json:"reranker_model"`
	RelevanceThreshold float64 `json:"relevance_threshold"`
}

type CompressionConfig struct {
	CompressionRatio float64 `json:"compression_ratio"`
}

type RetrievedChunk struct {
	Content   string  `json:"content"`
	Relevance float64 `json:"relevance"`
	Source    string  `json:"source"`
}

type MemoryAnalysis struct {
	RAGConfig         RAGConfig         `json:"rag_config"`
	RerankConfig      RerankConfig      `json:"rerank_config"`
	CompressionConfig CompressionConfig `json:"compression_config"`
	Importance        MemoryImportance  `json:"importance"`
	RetrievedChunks   []RetrievedChunk  `json:"retrieved_chunks"`
	CompressedContext string            `json:"compressed_context"`
}

type MemoryResult struct {
	Output     string
	Confidence float64
	Analysis   MemoryAnalysis
}

type MemoryEngine struct {
	gemini            *ml.GeminiClient
	store             types.MemoryStore
	ragConfig         RAGConfig
	rerankConfig      RerankConfig
	compressionConfig CompressionConfig
}

func NewMemoryEngine(gemini *ml.GeminiClient, store types.MemoryStore) *MemoryEngine {
	return &MemoryEngine{
		gemini: gemini,
		store:  store,
		ragConfig: RAGConfig{
			ChunkSize:     768,
			ChunkOverlap:  96,
			RetrievalTopK: 6,
			SessionWindow: 4,
		},
		rerankConfig: RerankConfig{
			Model:              "Cross-Encoder-BGE-Reranker-style",
			RelevanceThreshold: 0.50,
		},
		compressionConfig: CompressionConfig{
			CompressionRatio: 0.50,
		},
	}
}

func (e *MemoryEngine) AnalyzeMemory(ctx context.Context, sessionID, input string) MemoryResult {
	importance := e.estimateImportance(input)
	retrieved := e.retrieveChunks(ctx, sessionID, input)
	compressed := e.compressContext(retrieved)
	output := e.composeMemoryOutput(ctx, input, importance, compressed)

	confidence := 0.62 + float64(importance)*0.08
	if len(retrieved) > 0 {
		confidence += 0.12
	}
	if confidence > 0.99 {
		confidence = 0.99
	}

	return MemoryResult{
		Output:     output,
		Confidence: confidence,
		Analysis: MemoryAnalysis{
			RAGConfig:         e.ragConfig,
			RerankConfig:      e.rerankConfig,
			CompressionConfig: e.compressionConfig,
			Importance:        importance,
			RetrievedChunks:   retrieved,
			CompressedContext: compressed,
		},
	}
}

func (e *MemoryEngine) estimateImportance(input string) MemoryImportance {
	inputLower := strings.ToLower(input)
	switch {
	case containsAny(inputLower, "critical", "urgent", "security", "production", "legal", "important"):
		return ImportanceCritical
	case containsAny(inputLower, "plan", "architecture", "decision", "memory", "context"):
		return ImportanceHigh
	case containsAny(inputLower, "question", "explain", "help"):
		return ImportanceMedium
	default:
		return ImportanceLow
	}
}

func (e *MemoryEngine) retrieveChunks(ctx context.Context, sessionID, input string) []RetrievedChunk {
	candidates := make([]RetrievedChunk, 0, e.ragConfig.RetrievalTopK*2)

	if sessionHistory, err := e.store.Retrieve(ctx, sessionID, e.ragConfig.SessionWindow); err == nil && strings.TrimSpace(sessionHistory) != "" {
		for _, chunk := range chunkText(sessionHistory, e.ragConfig.ChunkSize/8, e.ragConfig.ChunkOverlap/8) {
			score := rerankMemoryChunk(input, chunk, "session_history")
			if score >= e.rerankConfig.RelevanceThreshold*0.85 {
				candidates = append(candidates, RetrievedChunk{
					Content:   chunk,
					Relevance: score,
					Source:    "session_history",
				})
			}
		}
	}

	if raw, err := e.store.Search(ctx, input, e.ragConfig.RetrievalTopK); err == nil && strings.TrimSpace(raw) != "" {
		for _, chunk := range chunkText(raw, e.ragConfig.ChunkSize/8, e.ragConfig.ChunkOverlap/8) {
			score := rerankMemoryChunk(input, chunk, "global_search")
			if score >= e.rerankConfig.RelevanceThreshold {
				candidates = append(candidates, RetrievedChunk{
					Content:   chunk,
					Relevance: score,
					Source:    "global_search",
				})
			}
		}
	}

	if len(candidates) == 0 {
		return nil
	}

	ranked := dedupeRetrievedChunks(candidates)
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].Relevance == ranked[j].Relevance {
			return ranked[i].Source < ranked[j].Source
		}
		return ranked[i].Relevance > ranked[j].Relevance
	})
	if len(ranked) > e.ragConfig.RetrievalTopK {
		ranked = ranked[:e.ragConfig.RetrievalTopK]
	}
	return ranked
}

func (e *MemoryEngine) compressContext(chunks []RetrievedChunk) string {
	if len(chunks) == 0 {
		return ""
	}

	parts := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		words := strings.Fields(chunk.Content)
		keep := int(float64(len(words)) * e.compressionConfig.CompressionRatio)
		if keep < 8 {
			keep = len(words)
		}
		if keep > len(words) {
			keep = len(words)
		}
		prefix := ""
		if chunk.Source != "" {
			prefix = "[" + chunk.Source + "] "
		}
		parts = append(parts, prefix+strings.Join(words[:keep], " "))
	}
	return strings.Join(parts, " | ")
}

func (e *MemoryEngine) composeMemoryOutput(ctx context.Context, input string, importance MemoryImportance, compressed string) string {
	fallback := fmt.Sprintf("Memory importance=%d. Retrieved context: %s", importance, compressed)
	if e.gemini == nil {
		return fallback
	}

	prompt := fmt.Sprintf(`Act as Cortex E: Memory Manager.
Input: %s
Importance: %d
Retrieved context: %s
RAG config: chunk_size=%d, overlap=%d, top_k=%d
Reranker: %s threshold=%.2f
Compression ratio: %.2f
Session window: %d

Produce a concise memory synthesis for downstream reasoning.`, input, importance, compressed, e.ragConfig.ChunkSize, e.ragConfig.ChunkOverlap, e.ragConfig.RetrievalTopK, e.rerankConfig.Model, e.rerankConfig.RelevanceThreshold, e.compressionConfig.CompressionRatio, e.ragConfig.SessionWindow)

	response, err := e.gemini.Ask(ctx, prompt)
	if err != nil || strings.TrimSpace(response) == "" {
		return fallback
	}
	return response
}

func (e *MemoryEngine) SynapticPruning(importance MemoryImportance, accessCount int) bool {
	return importance == ImportanceLow && accessCount < 1
}

func chunkText(text string, chunkSize, overlap int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	if chunkSize <= 0 {
		chunkSize = 64
	}
	if overlap < 0 {
		overlap = 0
	}

	chunks := make([]string, 0)
	step := chunkSize - overlap
	if step <= 0 {
		step = chunkSize
	}

	for start := 0; start < len(words); start += step {
		end := start + chunkSize
		if end > len(words) {
			end = len(words)
		}
		chunks = append(chunks, strings.Join(words[start:end], " "))
		if end == len(words) {
			break
		}
	}
	return chunks
}

func lexicalRelevance(query, text string) float64 {
	queryTokens := strings.Fields(strings.ToLower(query))
	textLower := strings.ToLower(text)
	if len(queryTokens) == 0 {
		return 0
	}

	matches := 0
	for _, token := range queryTokens {
		if strings.Contains(textLower, token) {
			matches++
		}
	}
	return float64(matches) / float64(len(queryTokens))
}

func rerankMemoryChunk(query, chunk, source string) float64 {
	lexical := lexicalRelevance(query, chunk)
	sourceBoost := 0.0
	switch source {
	case "session_history":
		sourceBoost = 0.12
	case "global_search":
		sourceBoost = 0.05
	}
	densityBoost := 0.0
	if len(strings.Fields(chunk)) <= 80 {
		densityBoost = 0.06
	}
	score := lexical*0.82 + sourceBoost + densityBoost
	if score > 0.99 {
		return 0.99
	}
	return score
}

func dedupeRetrievedChunks(chunks []RetrievedChunk) []RetrievedChunk {
	seen := make(map[string]RetrievedChunk, len(chunks))
	for _, chunk := range chunks {
		key := strings.Join(strings.Fields(strings.ToLower(chunk.Content)), " ")
		if existing, ok := seen[key]; !ok || chunk.Relevance > existing.Relevance {
			seen[key] = chunk
		}
	}
	out := make([]RetrievedChunk, 0, len(seen))
	for _, chunk := range seen {
		out = append(out, chunk)
	}
	return out
}

func containsAny(input string, keywords ...string) bool {
	for _, keyword := range keywords {
		if strings.Contains(input, keyword) {
			return true
		}
	}
	return false
}
