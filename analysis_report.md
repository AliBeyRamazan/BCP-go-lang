# Brain AI Analysis Report

## Current alignment

Brain AI is aligned with the intended architecture at a high level:

- multi-cortex processing exists
- modules run in parallel
- results are fused in a central integration layer
- local cortex memory is compressed with `zstd`
- global memory now persists on disk
- the pipeline tracks requests, supports timeout and cancel, and syncs feedback into memory

## Important clarification

The description says "6 autonomous cortices", but the actual system now contains 7:

1. `sensory`
2. `pattern`
3. `thinking`
4. `memory`
5. `decision`
6. `planning`
7. `regulation`

So the repo is not drifting away from the concept; it has evolved into a slightly richer version of it.

## Folder architecture summary

### `core/`

- `router.go`: parallel dispatch to registered cortex modules
- `integration.go`: weighted fusion, confidence aggregation, plan extraction, conflict-aware synthesis

### `modules/`

Every cortex follows the same structure:

- `cortex.go`: public module entrypoint
- `engine.go`: AI/ML or heuristic core behavior
- `logic.go`: coordination layer
- `storage.go`: local compressed memory access

### `pipeline/`

- `input_processor.go`: decomposition into cortex-specific subtasks
- `orchestrator.go`: startup, registration, memory sync
- `channels.go`: typed async channels
- `pipeline.go`: stage-based data flow with tracked requests

### `pkg/`

- `pkg/types`: domain contracts
- `pkg/cortex`: shared base cortex behavior
- `pkg/storage`: global memory plus compression
- `pkg/ml`: Gemini client and local inference helpers

### `data/memory/`

- `data/memory/cortex/<module>/`: local cortex memory
- `data/memory/*.zst`: persisted global session memory

## Remaining limits

The system is structurally aligned, but still a prototype in these areas:

- some AI layers remain heuristic rather than production-grade models
- vector search is lightweight rather than a full ANN service
- the biology inspiration is architectural, not a literal neuroscientific simulation

## Validation

The codebase compiles and tests pass with:

```bash
go test ./...
```
