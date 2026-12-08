package router

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// WorkerHandler defines the contract for task execution by any worker.
type WorkerHandler interface {
	Execute(ctx context.Context, task string) (string, error)
}

// SynthesisFunc defines the signature for cold path worker generation.
type SynthesisFunc func(ctx context.Context, patternKey string, task string) (WorkerHandler, error)

// Router manages Hot/Cold path routing and telemetry for the agent orchestrator.
type Router struct {
	mu          sync.RWMutex
	workers     map[string]WorkerHandler
	synthesizer SynthesisFunc
	tracer      *Tracer
}

// NewRouter initializes and returns a new Router instance.
func NewRouter(synthesizer SynthesisFunc) *Router {
	return &Router{
		workers:     make(map[string]WorkerHandler),
		synthesizer: synthesizer,
		tracer:      NewTracer(),
	}
}

// Route directs the incoming task to an existing worker (Hot Path)
// or triggers dynamic synthesis of a new worker (Cold Path).
func (r *Router) Route(ctx context.Context, patternKey string, task string) (string, error) {
	startTime := time.Now()

	r.mu.RLock()
	worker, exists := r.workers[patternKey]
	r.mu.RUnlock()

	if exists {
		obs, err := worker.Execute(ctx, task)
		if err != nil {
			return "", err
		}

		r.tracer.LogTrace(ExecutionTrace{
			PatternKey:    patternKey,
			PathType:      "HOT_PATH",
			Thought:       fmt.Sprintf("Cached worker found in registry for pattern '%s'. Bypassing synthesis.", patternKey),
			Action:        "Execute cached WorkerHandler directly",
			Observation:   obs,
			ExecutionTime: time.Since(startTime),
		})

		return obs, nil
	}

	if r.synthesizer == nil {
		return "", fmt.Errorf("synthesizer is not configured")
	}

	newWorker, err := r.synthesizer(ctx, patternKey, task)
	if err != nil {
		return "", fmt.Errorf("cold path synthesis failed: %w", err)
	}

	r.mu.Lock()
	r.workers[patternKey] = newWorker
	r.mu.Unlock()

	obs, err := newWorker.Execute(ctx, task)
	if err != nil {
		return "", err
	}

	r.tracer.LogTrace(ExecutionTrace{
		PatternKey:    patternKey,
		PathType:      "COLD_PATH",
		Thought:       fmt.Sprintf("Pattern '%s' is unknown. Invoking reasoning synthesizer to build and register a dedicated worker.", patternKey),
		Action:        "Synthesize worker, register route, and execute task",
		Observation:   obs,
		ExecutionTime: time.Since(startTime),
	})

	return obs, nil
}