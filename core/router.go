package core

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"

	"brain/pkg/types"
)

type Router struct {
	mu      sync.RWMutex
	modules map[types.ModuleID]types.Module
	logger  *slog.Logger
}

func NewRouter(logger *slog.Logger) *Router {
	return &Router{
		modules: make(map[types.ModuleID]types.Module),
		logger:  logger,
	}
}

func (r *Router) Register(m types.Module) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.modules[m.ID()] = m
}

func (r *Router) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.modules)
}

func (r *Router) ModuleIDs() []types.ModuleID {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids := make([]types.ModuleID, 0, len(r.modules))
	for id := range r.modules {
		ids = append(ids, id)
	}

	sort.Slice(ids, func(i, j int) bool {
		return ids[i] < ids[j]
	})

	return ids
}

func (r *Router) HealthSnapshot() map[types.ModuleID]bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	snapshot := make(map[types.ModuleID]bool, len(r.modules))
	for id, mod := range r.modules {
		snapshot[id] = mod.Health()
	}
	return snapshot
}

func (r *Router) Route(ctx context.Context, signal types.Signal) (map[types.ModuleID]types.ModuleResult, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	results := make(map[types.ModuleID]types.ModuleResult)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for id, mod := range r.modules {
		wg.Add(1)
		go func(m types.Module, mid types.ModuleID) {
			defer wg.Done()

			targetedSignal := signal
			if part, ok := signal.Decomposition[mid]; ok {
				targetedSignal.Raw = part
			}

			res := m.Process(ctx, targetedSignal)
			mu.Lock()
			results[mid] = res
			mu.Unlock()
		}(mod, id)
	}

	wg.Wait()

	if len(results) == 0 {
		return nil, fmt.Errorf("no results from cortex modules")
	}

	return results, nil
}
