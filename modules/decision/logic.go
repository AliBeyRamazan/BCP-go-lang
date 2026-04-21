package decision

import (
	"context"

	"brain/pkg/ml"
)

type LocalLogic struct {
	engine *DecisionEngine
}

func NewLocalLogic(gemini *ml.GeminiClient) *LocalLogic {
	return &LocalLogic{
		engine: NewDecisionEngine(gemini),
	}
}

func (l *LocalLogic) BrainDecisionCycle(ctx context.Context, input string) DecisionResult {
	return l.engine.MakeDecision(ctx, input)
}
