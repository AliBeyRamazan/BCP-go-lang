package memory

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"brain/pkg/cortex"
	"brain/pkg/ml"
	"brain/pkg/types"
)

type MemoryCortex struct {
	*cortex.BaseCortex
	memory *LocalMemory
	logic  *LocalLogic
}

func NewMemoryCortex(baseDir string, cfg types.BrainConfig, store types.MemoryStore, gemini *ml.GeminiClient, logger *slog.Logger) *MemoryCortex {
	engine := NewMemoryEngine(gemini, store)
	base, _ := cortex.NewBaseCortex(types.Memory, baseDir, logger)
	return &MemoryCortex{
		BaseCortex: base,
		memory:     NewLocalMemory(base),
		logic:      NewLocalLogic(engine),
	}
}

func (c *MemoryCortex) ID() types.ModuleID { return types.Memory }

func (c *MemoryCortex) Process(ctx context.Context, signal types.Signal) types.ModuleResult {
	start := time.Now()
	signal, contractMeta := cortex.SanitizeSignal(signal, c.ID())

	memoryResult := c.logic.PerformMemoryCycle(ctx, signal.SessionID, signal.Raw)
	detailedOutput := cortex.BuildSpecialistReport(
		"Cortex E - Memory Manager Report",
		memoryResult.Output,
		[]string{
			"Importance level: " + fmt.Sprintf("%d", memoryResult.Analysis.Importance),
			"Retrieved chunks: " + fmt.Sprintf("%d", len(memoryResult.Analysis.RetrievedChunks)),
			"Compressed context prepared for downstream reasoning.",
		},
		cortex.CollectConditional(
			cortex.ConditionalItem{Condition: len(memoryResult.Analysis.RetrievedChunks) == 0, Message: "No strong historical memory chunks were recovered."},
			cortex.ConditionalItem{Condition: memoryResult.Analysis.CompressedContext == "", Message: "Compressed context is empty, so downstream context support is limited."},
		),
		[]string{
			"Prefer retrieved and compressed context when generating a final response.",
			"Escalate confidence cautiously if no historical support is found.",
		},
	)

	metadata := map[string]interface{}{
		"memory_importance":  memoryResult.Analysis.Importance,
		"synaptic_pruning":   false,
		"rag_config":         memoryResult.Analysis.RAGConfig,
		"rerank_config":      memoryResult.Analysis.RerankConfig,
		"compression_config": memoryResult.Analysis.CompressionConfig,
		"retrieved_chunks":   memoryResult.Analysis.RetrievedChunks,
		"compressed_context": memoryResult.Analysis.CompressedContext,
		"retrieval_sources":  collectRetrievalSources(memoryResult.Analysis.RetrievedChunks),
	}
	for key, value := range contractMeta {
		metadata[key] = value
	}

	if err := c.memory.Store(signal.ID, []byte(detailedOutput)); err != nil {
		c.MarkFailure(err)
		metadata["storage_error"] = err.Error()
		return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, memoryResult.Confidence, metadata, err)
	}

	c.MarkHealthy()
	return cortex.FinalizeResult(c.ID(), signal, start, detailedOutput, memoryResult.Confidence, metadata, nil)
}

func (c *MemoryCortex) Health() bool { return c.BaseCortex.Health() }
func (c *MemoryCortex) Reset()       { c.BaseCortex.ResetState() }

func collectRetrievalSources(chunks []RetrievedChunk) []string {
	seen := make(map[string]struct{}, len(chunks))
	sources := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk.Source == "" {
			continue
		}
		if _, ok := seen[chunk.Source]; ok {
			continue
		}
		seen[chunk.Source] = struct{}{}
		sources = append(sources, chunk.Source)
	}
	return sources
}
