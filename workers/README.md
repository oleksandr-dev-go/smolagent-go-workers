# Workers Package (`workers/`)

Domain models and worker implementations used by the `smolagent-go-workers` orchestrator.

## Contents

- `models.go` — Core domain models (`Receipt`, `Waiter`) and agent execution structures.
- `sql_worker.go` — SQLite-backed `WorkerHandler` (`modernc.org/sqlite`) executing SQL queries (such as `JOIN` aggregations across `receipts` and `waiters`).

## Role in the Orchestration Flow

- **First / Cold Execution:** `SQLWorker` handles initial or non-compiled executions against the shared SQLite database.
- **Recurring Patterns (`ENABLE_COMPILED_WORKER=true`):** Once a pattern repeats (`hits == 2`), `Synthesizer` triggers an asynchronous background build of a standalone worker binary under `.generated_workers/<pattern_key>/worker` (rooted at the module directory via `go.mod`), communicating over `stdio` with JSON (`workerPayload` / `workerResponse`).