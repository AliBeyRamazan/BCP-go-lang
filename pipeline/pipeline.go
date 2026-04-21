package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"brain/pkg/types"
)

type pendingRequest struct {
	result chan types.FusionResult
	err    chan error
}

// Pipeline orchestrates the reactive flow of data.
type Pipeline struct {
	channels *PipelineChannels
	orch     *Orchestrator
	logger   *slog.Logger

	pendingMu sync.Mutex
	pending   map[string]pendingRequest
}

func NewPipeline(orch *Orchestrator, logger *slog.Logger) *Pipeline {
	return &Pipeline{
		channels: orch.channels,
		orch:     orch,
		logger:   logger,
		pending:  make(map[string]pendingRequest),
	}
}

func (p *Pipeline) RunBackground(ctx context.Context) {
	p.logger.Info("AI Brain Reactive Pipeline activated")

	go p.stage1Decomposition(ctx)
	go p.stage2Routing(ctx)
	go p.stage3Fusion(ctx)
	go p.stage4Feedback(ctx)
}

func (p *Pipeline) stage1Decomposition(ctx context.Context) {
	for {
		select {
		case signal := <-p.channels.Ingress:
			p.logger.Debug("Stage 1: Decomposing input", "id", signal.ID)
			opCtx, cancel := p.withSignalContext(ctx, signal)
			decomp, err := p.orch.inputProc.Decompose(opCtx, signal.Raw)
			cancel()
			if err != nil {
				p.logger.Warn("Decomposition failed, using fallback", "error", err)
				decomp = p.orch.inputProc.fallback(signal.Raw)
			}
			signal.Decomposition = decomp
			p.channels.Processing <- signal
		case <-ctx.Done():
			p.failAll(ctx.Err())
			return
		}
	}
}

func (p *Pipeline) stage2Routing(ctx context.Context) {
	for {
		select {
		case signal := <-p.channels.Processing:
			p.logger.Debug("Stage 2: Parallel cognitive routing", "id", signal.ID)
			opCtx, cancel := p.withSignalContext(ctx, signal)
			results, err := p.orch.router.Route(opCtx, signal)
			cancel()
			if err != nil {
				routingErr := fmt.Errorf("routing failed for signal %s: %w", signal.ID, err)
				p.channels.Error <- routingErr
				p.fail(signal.ID, routingErr)
				continue
			}
			p.channels.Integrated <- SignalWithResults{
				Signal:  signal,
				Results: results,
			}
		case <-ctx.Done():
			p.failAll(ctx.Err())
			return
		}
	}
}

func (p *Pipeline) stage3Fusion(ctx context.Context) {
	for {
		select {
		case data := <-p.channels.Integrated:
			p.logger.Debug("Stage 3: Result fusion", "id", data.Signal.ID)
			opCtx, cancel := p.withSignalContext(ctx, data.Signal)
			fusion, err := p.orch.integrator.Fuse(opCtx, data.Signal, data.Results)
			cancel()
			if err != nil {
				fusionErr := fmt.Errorf("fusion failed for signal %s: %w", data.Signal.ID, err)
				p.channels.Error <- fusionErr
				p.fail(data.Signal.ID, fusionErr)
				continue
			}
			p.channels.Internal <- fusion
		case <-ctx.Done():
			p.failAll(ctx.Err())
			return
		}
	}
}

func (p *Pipeline) stage4Feedback(ctx context.Context) {
	for {
		select {
		case fusion := <-p.channels.Internal:
			p.logger.Debug("Stage 4: Feedback loop & Memory sync", "session", fusion.SessionID, "signal_id", fusion.SignalID)
			p.orch.syncGlobalMemory(fusion)
			p.complete(fusion)
			p.channels.Fusion <- fusion
		case <-ctx.Done():
			p.failAll(ctx.Err())
			return
		}
	}
}

func (p *Pipeline) Submit(signal types.Signal) {
	p.channels.Ingress <- signal
}

func (p *Pipeline) SubmitTracked(signal types.Signal) (<-chan types.FusionResult, <-chan error) {
	resultCh := make(chan types.FusionResult, 1)
	errCh := make(chan error, 1)

	p.pendingMu.Lock()
	p.pending[signal.ID] = pendingRequest{result: resultCh, err: errCh}
	p.pendingMu.Unlock()

	p.channels.Ingress <- signal
	return resultCh, errCh
}

func (p *Pipeline) Cancel(signalID string, err error) {
	if err == nil {
		err = context.Canceled
	}
	p.fail(signalID, err)
}

func (p *Pipeline) Results() <-chan types.FusionResult {
	return p.channels.Fusion
}

func (p *Pipeline) Errors() <-chan error {
	return p.channels.Error
}

func (p *Pipeline) PendingCount() int {
	p.pendingMu.Lock()
	defer p.pendingMu.Unlock()
	return len(p.pending)
}

func (p *Pipeline) complete(fusion types.FusionResult) {
	p.pendingMu.Lock()
	req, ok := p.pending[fusion.SignalID]
	if ok {
		delete(p.pending, fusion.SignalID)
	}
	p.pendingMu.Unlock()

	if !ok {
		return
	}

	req.result <- fusion
	close(req.result)
	close(req.err)
}

func (p *Pipeline) fail(signalID string, err error) {
	p.pendingMu.Lock()
	req, ok := p.pending[signalID]
	if ok {
		delete(p.pending, signalID)
	}
	p.pendingMu.Unlock()

	if !ok {
		return
	}

	req.err <- err
	close(req.result)
	close(req.err)
}

func (p *Pipeline) failAll(err error) {
	p.pendingMu.Lock()
	pending := p.pending
	p.pending = make(map[string]pendingRequest)
	p.pendingMu.Unlock()

	for _, req := range pending {
		req.err <- err
		close(req.result)
		close(req.err)
	}
}

func (p *Pipeline) withSignalContext(parent context.Context, signal types.Signal) (context.Context, context.CancelFunc) {
	parent = types.WithTenant(parent, signal.TenantID)
	if p.orch.cfg.ProcessTimeout <= 0 {
		return context.WithCancel(parent)
	}

	return context.WithTimeout(parent, p.orch.cfg.ProcessTimeout)
}
