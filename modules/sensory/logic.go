package sensory

import (
	"context"

	"brain/pkg/ml"
)

type LocalLogic struct {
	engine *SensoryEngine
}

func NewLocalLogic(gemini *ml.GeminiClient) *LocalLogic {
	return &LocalLogic{
		engine: NewSensoryEngine(gemini),
	}
}

// BrainPerceptionCycle handles the active selection and interpretation of signals.
func (l *LocalLogic) BrainPerceptionCycle(ctx context.Context, input string) SensoryResult {
	return l.engine.ActivePerception(ctx, input)
}
