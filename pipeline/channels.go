package pipeline

import (
	"brain/pkg/types"
)

// PipelineChannels holds the typed channels for the reactive data flow.
type PipelineChannels struct {
	Ingress    chan types.Signal       // Entry point
	Processing chan types.Signal       // Ready for routing
	Integrated chan SignalWithResults  // Ready for fusion
	Internal   chan types.FusionResult // Raw fusion result for internal sync
	Fusion     chan types.FusionResult // Final synced result for output
	Error      chan error              // Error stream
}

type SignalWithResults struct {
	Signal  types.Signal
	Results map[types.ModuleID]types.ModuleResult
}

func NewPipelineChannels(bufferSize int) *PipelineChannels {
	return &PipelineChannels{
		Ingress:    make(chan types.Signal, bufferSize),
		Processing: make(chan types.Signal, bufferSize),
		Integrated: make(chan SignalWithResults, bufferSize),
		Internal:   make(chan types.FusionResult, bufferSize),
		Fusion:     make(chan types.FusionResult, bufferSize),
		Error:      make(chan error, bufferSize),
	}
}
