# Smolagent Go Dynamic Workers Pattern

A high-performance architectural pattern in Go for Hot/Cold path agent orchestration, low-latency worker caching, and structured ReAct execution telemetry.

## Core Idea & Inspiration

Inspired by the `smolagents` [`text_to_sql.md`](https://github.com/huggingface/smolagents/blob/main/docs/source/en/examples/text_to_sql.md) workflow, this `LLM-Go` experiment explores using AI as the reasoning/processing criterion on first or complex cases, and **automatically generating/spawning dedicated workers or microservices for repeated identical patterns** to optimize latency, cost, and core stability (`Zero Core Impact`).

## Architecture Overview

Traditional AI agent workflows often execute generated logic dynamically inside the main execution loop, which can increase latency, complicate observability, and introduce stability risks.

This repository separates execution into two paths:

1. **Cold Path (Synthesis & Registration):** When a task pattern is not yet registered, `Router` invokes `Synthesizer.SynthesizeAndSpawn(...)` to analyze the pattern, initialize a worker (currently `SQLWorker` backed by SQLite), and store it in the registry under `sync.RWMutex`.
2. **Hot Path (Cached Execution):** Repeated requests with the same `patternKey` read from the worker registry using `RLock()` and execute directly with `Zero Core Impact`—bypassing synthesis overhead.

> **Current Implementation Note (Simulated LLM vs. Real LLM):** `Synthesizer` currently simulates LLM reasoning and worker initialization delay (`500ms`) locally without making live network calls to an external LLM API. This keeps routing, concurrency, and telemetry tests deterministic and free of external rate limits. Replacing the mock synthesis logic with a real LLM HTTP client and SQL/code validation is a planned next step.

## Project Structure

- `cmd/main.go` — Entry point that initializes SQLite (`modernc.org/sqlite`), seeds sample `receipts` and `waiters` tables, and runs `COLD_PATH` followed by `HOT_PATH`.
- `router/routing.go` — Thread-safe `Router` (`sync.RWMutex`) managing cached `WorkerHandler` instances, cold-path synthesis, and trace reporting.
- `router/synthesizer.go` — Cold-path `Synthesizer` responsible for pattern analysis and spawning/returning a `WorkerHandler`.
- `router/tracer.go` — `Tracer` and `ExecutionTrace` reporting `PatternKey`, `PathType` (`COLD_PATH` / `HOT_PATH`), `Duration`, and ReAct fields (`Thought`, `Action`, `Observation`).
- `router/routing_test.go` — Unit and concurrency tests (`go test -race`) verifying cold-to-hot cache promotion and parallel hot-path safety.
- `workers/models.go` — Core agent step/message structures and domain models (`Receipt`, `Waiter`).
- `workers/sql_worker.go` — SQLite-backed `WorkerHandler` implementation executing queries such as `JOIN` aggregations.

## Observability & Tracer

Each `Router.Route(...)` call emits a structured `[ AGENT TRACE REPORT ]` block containing:

- `Pattern Key` — Task pattern identifier (for example, `sql_join_waiters_receipts`).
- `Path Type` — `COLD_PATH` on first synthesis or `HOT_PATH` on cache hit.
- `Duration` — Measured wall-clock duration (`~502ms` during simulated cold synthesis vs. `~220µs` on hot cache execution in local runs).
- `Thought` / `Action` / `Observation` — ReAct-style execution trace for debugging and latency analysis.

## Execution Modes, Status & Expected Results

### Real LLM Call & Local Stub Fallback

By default, `Synthesizer.SynthesizeAndSpawn` uses a deterministic local stub (`500ms` simulated delay) so local runs and tests stay fast, repeatable, and independent of network availability or API rate limits.

To test a live LLM endpoint once, enable `USE_REAL_LLM=true` and provide `LLM_API_KEY` (with optional `LLM_ENDPOINT` and `LLM_MODEL`):

    USE_REAL_LLM=true LLM_API_KEY="your_api_key" go run cmd/main.go

If the live LLM call fails (for example, missing/invalid key, network error, or non-2xx status), `Synthesizer` logs the failure and safely falls back to the local stub so the orchestration flow still completes.

### Current Status

- Core `Router` (`sync.RWMutex`), `Synthesizer`, `SQLWorker` (`modernc.org/sqlite`), and `Tracer` (`ExecutionTrace` with ReAct `Thought`, `Action`, `Observation`) are implemented.
- Unit and concurrency tests (`go test -v -race ./router/...`) pass without race conditions.
- Repository license (`LICENSE`, MIT) and initial documentation (`README.md`, `PARKING.md`) are prepared for GitHub.
- Automatic generation and compilation of standalone worker/microservice binaries for recurring patterns is the next implementation step.

### Expected Results

- **Unit & Race Tests (`go test -v -race ./router/...`):** All tests pass (`PASS`) with zero data races; first execution hits `COLD_PATH` once, while repeated or concurrent executions for the same pattern hit `HOT_PATH`.
- **Demo Run (`go run cmd/main.go`):**
  - **Request 1 (`COLD_PATH`):** Invokes `Synthesizer`, runs the sample SQL `JOIN` query across `receipts` and `waiters`, prints `[ AGENT TRACE REPORT ]` with `COLD_PATH` and latency in hundreds of milliseconds (for example, `~315ms–505ms`), and outputs `waiter_name: Michael Watts total_tips: 205.2`.
  - **Request 2 (`HOT_PATH`):** Skips synthesis, reuses the cached worker from the registry, prints `[ AGENT TRACE REPORT ]` with `HOT_PATH` and latency in microseconds (`~190µs–300µs`), and returns the same result with `Zero Core Impact`.

## Roadmap

### Future Concept Evolution: Protobuf Contracts & Containerized Workers

- **Protobuf & Typed RPC:** As the dynamic worker/microservice pattern matures beyond local CLI execution, synthesis can generate a pattern-scoped `.proto` contract and run `protoc` to generate Go client/server stubs over gRPC or RPC.
- **Local vs. Production Spawning:** Local development can compile standalone binaries (`go build`) for fast iteration, while production deployments can generate a `Dockerfile`, validate generated code, build versioned container images in an isolated pipeline, and register healthy service endpoints for `HOT_PATH` routing with `Zero Core Impact`.

## Getting Started

    git clone https://github.com/oleksandr-dev-go/smolagent-go-workers.git
    cd smolagent-go-workers
    go mod tidy
    go get modernc.org/sqlite
    go run cmd/main.go

### Compiled Workers (`ENABLE_COMPILED_WORKER`)

By default, `Synthesizer` uses a deterministic local stub. Set `ENABLE_COMPILED_WORKER=true` to compile standalone Go workers once a pattern repeats (`hits >= 2`):

```bash
ENABLE_COMPILED_WORKER=true go test -race ./...
ENABLE_COMPILED_WORKER=true go run cmd/main.go
```
Generated binaries are written to `.generated_workers/` (git-ignored) and can be cleared with:

```bash
rm -rf .generated_workers/*
```