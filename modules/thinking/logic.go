package thinking

import (
	"context"

	"brain/pkg/ml"
)

type LocalLogic struct {
	engine *ThinkingEngine
}

func NewLocalLogic(engine *ml.InferenceEngine, gemini *ml.GeminiClient) *LocalLogic {
	return &LocalLogic{
		engine: NewThinkingEngine(gemini, engine),
	}
}

func (l *LocalLogic) ProcessCognitiveFlow(ctx context.Context, input string) ThinkingResult {
	return l.engine.BrainThink(ctx, input)
}
