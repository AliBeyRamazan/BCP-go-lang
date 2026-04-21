package memory

import "context"

type LocalLogic struct {
	engine *MemoryEngine
}

func NewLocalLogic(engine *MemoryEngine) *LocalLogic {
	return &LocalLogic{engine: engine}
}

func (l *LocalLogic) PerformMemoryCycle(ctx context.Context, sessionID, input string) MemoryResult {
	return l.engine.AnalyzeMemory(ctx, sessionID, input)
}
