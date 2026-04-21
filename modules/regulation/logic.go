package regulation

import (
	"context"

	"brain/pkg/ml"
	"brain/pkg/types"
)

type LocalLogic struct {
	engine *RegulationEngine
}

func NewLocalLogic(gemini *ml.GeminiClient) *LocalLogic {
	return &LocalLogic{
		engine: NewRegulationEngine(gemini),
	}
}

func (l *LocalLogic) BrainRegulationCycle(ctx context.Context, signal types.Signal) RegulationResult {
	return l.engine.HomeostaticControl(ctx, signal)
}
