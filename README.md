Plaintext

# Smolagent Go Dynamic Workers Pattern

A high-performance architectural pattern in Go for Hot/Cold path agent orchestration, asynchronous background compilation of recurring task patterns, low-latency worker caching, and structured ReAct execution telemetry.

## Core Idea & Inspiration

Inspired by the smolagents text_to_sql.md workflow (https://github.com/huggingface/smolagents/blob/main/docs/source/en/examples/text_to_sql.md), this LLM-Go experiment uses AI / synthesis for first or complex cases and automatically compiles and reuses dedicated standalone workers for repeated patterns to optimize latency, cost, and core stability (Zero Core Impact).

## Architecture Overview

This orchestrator separates execution across Cold/Warm synthesis and Hot execution paths with thread-safe state management:

1. First Request (COLD_PATH / Initial Execution): When a pattern is seen for the first time (hitCount == 1), Router invokes Synthesizer.SynthesizeAndSpawn(...) to initialize or return a worker (currently SQLWorker backed by SQLite) and caches it under sync.RWMutex.
2. Second Request (hits == 2 + Background Build): When ENABLE_COMPILED_WORKER=true and a pattern repeats on the 2nd hit, Synthesizer schedules triggerBackgroundWorkerBuild(...) asynchronously in a separate goroutine (buildStates transitions idle -> running -> ready or failed, guarded by inFlight and sync.Mutex) without blocking the active request.
3. Third & Subsequent Requests (hits >= 3 + Compiled Worker): Once hits >= 3 and the background build state is ready, Synthesizer loads or executes the compiled standalone worker binary from the module-rooted .generated_workers/ directory using the JSON-over-stdio contract (workerPayload / workerResponse), falling back cleanly to SQLWorker if the binary is unavailable or fails.
4. Hot Path (HOT_PATH): Repeated requests with a registered pattern key read from the worker registry using RLock() and execute with Zero Core Impact.

> Current Implementation Note (Simulated LLM vs. Real LLM): By default, Synthesizer.SynthesizeAndSpawn uses a deterministic local stub (500ms delay) so local runs and tests stay fast, repeatable, and independent of network rate limits. Set USE_REAL_LLM=true (and LLM_API_KEY) to invoke the live LLM HTTP path (callRealLLM) with automatic fallback on error.

## Project Structure

- cmd/main.go — Entry point that initializes SQLite (modernc.org/sqlite), seeds sample receipts and waiters tables, and runs COLD_PATH followed by HOT_PATH.
- router/routing.go — Thread-safe Router (sync.RWMutex) managing cached WorkerHandler instances, cold-path synthesis, and trace reporting.
- router/synthesizer.go — Cold-path Synthesizer managing hitCount, backgroundBuildState, async background builds (triggerBackgroundWorkerBuild), module-root path resolution (go.mod), and worker selection.
- router/compiler.go — Generates worker source code, compiles standalone Go binaries (worker), and executes them over stdio via JSON payloads/responses.
- router/tracer.go — Tracer and ExecutionTrace reporting PatternKey, PathType (COLD_PATH / HOT_PATH), Duration, and ReAct fields (Thought, Action, Observation).
- router/routing_test.go — Unit and concurrency tests (go test -race) verifying cold-to-hot cache promotion and parallel hot-path safety.
- router/background_worker_test.go — Tests for background worker compilation, race safety (-race), and isolated temp-dir artifact handling (t.TempDir()).
- workers/models.go — Core domain models (Receipt, Waiter) and execution structures.
- workers/sql_worker.go — SQLite-backed WorkerHandler implementation executing queries such as JOIN aggregations.
- workers/README.md — Package-level documentation for workers/.
- PARKING.md — Parked ideas and architectural notes (such as response equivalence and key pooling).

## Observability & Tracer

Each Router.Route(...) call emits a structured [ AGENT TRACE REPORT ] block containing:

- Pattern Key — Task pattern identifier (for example, sql_join_waiters_receipts).
- Path Type — COLD_PATH on first synthesis or HOT_PATH on cache hit.
- Duration — Measured wall-clock duration (~502ms during simulated cold synthesis vs. ~220µs on hot cache execution in local runs).
- Thought / Action / Observation — ReAct-style execution trace for debugging and latency analysis.

## Execution Modes, Status & Expected Results

### Real LLM Call & Local Stub Fallback

By default, Synthesizer.SynthesizeAndSpawn uses a deterministic local stub (500ms simulated delay) so local runs and tests stay fast, repeatable, and independent of network availability or API rate limits.

To test a live LLM endpoint once, enable USE_REAL_LLM=true and provide LLM_API_KEY (with optional LLM_ENDPOINT and LLM_MODEL):

    USE_REAL_LLM=true LLM_API_KEY="your_api_key" go run cmd/main.go

If the live LLM call fails (for example, missing/invalid key, network error, or non-2xx status), Synthesizer logs the failure and safely falls back to the local stub so the orchestration flow still completes.

### Current Status

- Core Router (sync.RWMutex), Synthesizer, SQLWorker (modernc.org/sqlite), and Tracer (ExecutionTrace with ReAct Thought, Action, Observation) are implemented.
- Asynchronous background compilation (hits == 2), build state tracking (backgroundBuildState), module-rooted .generated_workers/ resolution via go.mod, and JSON-over-stdio worker execution (hits >= 3) are implemented and verified with go vet and go test -race.
- Repository license (LICENSE, MIT) and documentation (README.md, workers/README.md, PARKING.md) are maintained in the repository.

### Expected Results

- Unit & Race Tests (go test -v -race ./router/...): All tests pass (PASS) with zero data races; first execution hits COLD_PATH once, while repeated or concurrent executions for the same pattern hit HOT_PATH.
- Demo Run (go run cmd/main.go):
  - Request 1 (COLD_PATH): Invokes Synthesizer, runs the sample SQL JOIN query across receipts and waiters, prints [ AGENT TRACE REPORT ] with COLD_PATH and latency in hundreds of milliseconds (for example, ~315ms–505ms), and outputs waiter_name: Michael Watts total_tips: 205.2.
  - Request 2 (HOT_PATH): Skips synthesis, reuses the cached worker from the registry, prints [ AGENT TRACE REPORT ] with HOT_PATH and latency in microseconds (~190µs–300µs), and returns the same result with Zero Core Impact.

## Roadmap

### Future Concept Evolution: Protobuf Contracts & Containerized Workers

- Protobuf & Typed RPC: As the dynamic worker/microservice pattern matures beyond local CLI execution, synthesis can generate a pattern-scoped .proto contract and run protoc to generate Go client/server stubs over gRPC or RPC.
- Local vs. Production Spawning: Local development can compile standalone binaries (go build) for fast iteration, while production deployments can generate a Dockerfile, validate generated code, build versioned container images in an isolated pipeline, and register healthy service endpoints for HOT_PATH routing with Zero Core Impact.

## Getting Started

    git clone https://github.com/oleksandr-dev-go/smolagent-go-workers.git
    cd smolagent-go-workers
    go mod tidy
    go get modernc.org/sqlite
    go run cmd/main.go

### Compiled Workers (ENABLE_COMPILED_WORKER)

By default, Synthesizer uses a deterministic local stub. Set ENABLE_COMPILED_WORKER=true to compile standalone Go workers once a pattern repeats (hits >= 2) and execute them on subsequent hits (hits >= 3):

ENABLE_COMPILED_WORKER=true go test -race ./...
ENABLE_COMPILED_WORKER=true go run cmd/main.go

Generated binaries are written under .generated_workers/<pattern_key>/ (resolved from the module root via go.mod, git-ignored) and can be cleared with:

rm -rf .generated_workers/*