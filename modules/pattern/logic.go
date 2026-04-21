package pattern

import (
	"context"

	"brain/pkg/ml"
	"brain/pkg/types"
)

type LocalLogic struct {
	engine *PatternEngine
}

func NewLocalLogic(engine *ml.InferenceEngine, store types.MemoryStore) *LocalLogic {
	return &LocalLogic{
		engine: NewPatternEngine(engine, store),
	}
}

func (l *LocalLogic) DetectPatterns(ctx context.Context, input, sessionID string) PatternResult {
	return l.engine.Analyze(ctx, input, sessionID)
}
