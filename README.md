# Smolagent Go Dynamic Workers Pattern

A high-performance architectural pattern in Go for Hot/Cold path agent orchestration, low-latency worker caching, and structured ReAct execution telemetry.

## Architecture Overview

Traditional AI agent workflows often execute generated logic dynamically inside the main execution loop, which can increase latency, complicate observability, and introduce stability risks.

This repository separates execution into two paths:

1. **Cold Path (Synthesis & Registration):** When a task pattern is not yet registered, `Router` invokes `Synthesizer.SynthesizeAndSpawn(...)` to analyze the pattern, initialize a worker (currently `SQLWorker` backed by SQLite), and store it in the registry under `sync.RWMutex`.
2. **Hot Path (Cached Execution):** Repeated requests with the same `patternKey` read from the worker registry using `RLock()` and execute directly with `Zero Core Impact`—bypassing synthesis overhead.

> **Current Implementation Note (Simulated LLM vs. Real LLM):** `Synthesizer` currently simulates LLM reasoning and worker initialization delay (`500ms`) locally without making live network calls to an external LLM API. This keeps routing, concurrency, and telemetry tests deterministic and free of external rate limits. Replacing the mock synthesis logic with a real LLM HTTP client and SQL/code validation is a planned next step.

## Project Structure

* `cmd/main.go` — Entry point that initializes SQLite (`modernc.org/sqlite`), seeds sample `receipts` and `waiters` tables, and runs `COLD_PATH` followed by `HOT_PATH`.
* `router/routing.go` — Thread-safe `Router` (`sync.RWMutex`) managing cached `WorkerHandler` instances, cold-path synthesis, and trace reporting.
* `router/synthesizer.go` — Cold-path `Synthesizer` responsible for pattern analysis and spawning/returning a `WorkerHandler`.
* `router/tracer.go` — `Tracer` and `ExecutionTrace` reporting `PatternKey`, `PathType` (`COLD_PATH` / `HOT_PATH`), `Duration`, and ReAct fields (`Thought`, `Action`, `Observation`).
* `router/routing_test.go` — Unit and concurrency tests (`go test -race`) verifying cold-to-hot cache promotion and parallel hot-path safety.
* `workers/models.go` — Core agent step/message structures and domain models (`Receipt`, `Waiter`).
* `workers/sql_worker.go` — SQLite-backed `WorkerHandler` implementation executing queries such as `JOIN` aggregations.

## Observability & Tracer

Each `Router.Route(...)` call emits a structured `[ AGENT TRACE REPORT ]` block containing:

* `Pattern Key` — Task pattern identifier (for example, `sql_join_waiters_receipts`).
* `Path Type` — `COLD_PATH` on first synthesis or `HOT_PATH` on cache hit.
* `Duration` — Measured wall-clock duration (`~502ms` during simulated cold synthesis vs. `~220µs` on hot cache execution in local runs).
* `Thought` / `Action` / `Observation` — ReAct-style execution trace for debugging and latency analysis.

## Getting Started

```bash
git clone [https://github.com/oleksandr-dev-go/smolagent-go-workers.git](https://github.com/oleksandr-dev-go/smolagent-go-workers.git)
cd smolagent-go-workers
go mod tidy
go get modernc.org/sqlite