package planning

import (
	"brain/pkg/ml"
	"context"
)

type LocalLogic struct {
	engine *PlanningEngine
}

func NewLocalLogic(gemini *ml.GeminiClient) *LocalLogic {
	return &LocalLogic{
		engine: NewPlanningEngine(gemini),
	}
}

// BrainPlanningCycle simulates high-level prefrontal strategic thought.
func (l *LocalLogic) BrainPlanningCycle(ctx context.Context, input, workingMemory string) (string, float64) {
	return l.engine.GenerateActionPlan(ctx, input, workingMemory)
}
