package router

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var safePatternRegex = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// workerPayload defines the structured JSON request sent to a compiled worker.
type workerPayload struct {
	// PatternKey identifies the task pattern for which the worker was synthesized.
	PatternKey string `json:"pattern_key"`
	// Task holds the raw task description or query to execute.
	Task string `json:"task"`
	// Params stores optional key-value parameters (e.g., limits, filters, or config overrides).
	Params map[string]string `json:"params,omitempty"`
}

// workerResponse defines the structured JSON response returned by a compiled worker.
type workerResponse struct {
	// PatternKey identifies the task pattern so the orchestrator can match the response to the request.
	PatternKey string `json:"pattern_key"`
	// Status indicates the execution outcome ("ok" or "error") without extra status codes at this stage.
	Status string `json:"status"`
	// Output holds the text or serialized result produced by the worker.
	Output string `json:"output,omitempty"`
	// Error contains a concise failure reason when Status is "error", or remains empty on success.
	Error string `json:"error,omitempty"`
}

// CompiledWorker executes a standalone compiled Go worker binary for a recurring pattern.
type CompiledWorker struct {
	patternKey string
	binaryPath string
	timeout    time.Duration
}

// Execute sends a JSON request to the compiled worker binary and decodes its JSON response.
func (w *CompiledWorker) Execute(ctx context.Context, input string) (string, error) {
	req := workerPayload{
		PatternKey: w.patternKey,
		Task:       input,
	}

	rawReq, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("marshal worker JSON payload: %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, w.binaryPath, string(rawReq))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("compiled worker failed (%w): %s", err, strings.TrimSpace(stderr.String()))
	}

	var resp workerResponse
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return "", fmt.Errorf("decode worker JSON response (%w): raw=%q", err, strings.TrimSpace(stdout.String()))
	}

	if resp.Status != "ok" {
		if resp.Error == "" {
			resp.Error = "unknown worker error"
		}
		return "", fmt.Errorf("worker returned status %q: %s", resp.Status, resp.Error)
	}

	return resp.Output, nil
}

// GenerateAndCompileWorker generates a standalone Go microservice/worker source file
// for a recurring task pattern, compiles it with `go build`, and returns a WorkerHandler.
func GenerateAndCompileWorker(ctx context.Context, baseDir string, patternKey string) (WorkerHandler, error) {
	cleanKey := safePatternRegex.ReplaceAllString(patternKey, "_")
	if cleanKey == "" {
		cleanKey = "default_worker"
	}

	workerDir := filepath.Join(baseDir, cleanKey)
	binName := "worker"
	if os.PathSeparator == '\\' {
		binName = "worker.exe"
	}
	binPath := filepath.Join(workerDir, binName)

	// Reuse an already compiled binary on disk to avoid redundant rebuilds on repeated hits.
	if info, err := os.Stat(binPath); err == nil && !info.IsDir() && info.Size() > 0 {
		return &CompiledWorker{
			patternKey: patternKey,
			binaryPath: binPath,
			timeout:    5 * time.Second,
		}, nil
	}

	if err := os.MkdirAll(workerDir, 0o755); err != nil {
		return nil, fmt.Errorf("create worker directory: %w", err)
	}

	srcPath := filepath.Join(workerDir, "main.go")

	// Generated standalone worker source code speaking JSON request/response.
	// Core orchestrator code remains untouched (Zero Core Impact).
	workerSource := fmt.Sprintf(`package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type workerPayload struct {
	// PatternKey identifies the task pattern for which the worker was synthesized.
	PatternKey string `+"`json:\"pattern_key\"`"+`
	// Task holds the raw task description or query to execute.
	Task string `+"`json:\"task\"`"+`
	// Params stores optional key-value parameters (e.g., limits, filters, or config overrides).
	Params map[string]string `+"`json:\"params,omitempty\"`"+`
}

type workerResponse struct {
	// PatternKey identifies the task pattern so the orchestrator can match the response to the request.
	PatternKey string `+"`json:\"pattern_key\"`"+`
	// Status indicates the execution outcome ("ok" or "error") without extra status codes at this stage.
	Status string `+"`json:\"status\"`"+`
	// Output holds the text or serialized result produced by the worker.
	Output string `+"`json:\"output,omitempty\"`"+`
	// Error contains a concise failure reason when Status is "error", or remains empty on success.
	Error string `+"`json:\"error,omitempty\"`"+`
}

// Standalone worker generated for recurring pattern: %s.
// Core orchestrator code remains untouched (Zero Core Impact).
func main() {
	raw := strings.TrimSpace(strings.Join(os.Args[1:], " "))
	if raw == "" {
		raw = "{\"pattern_key\":\"%s\",\"task\":\"default_task\"}"
	}

	var req workerPayload
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		resp := workerResponse{
			PatternKey: "%s",
			Status:     "error",
			Error:      fmt.Sprintf("invalid JSON request: %%v", err),
		}
		_ = json.NewEncoder(os.Stdout).Encode(resp)
		return
	}

	pattern := req.PatternKey
	if pattern == "" {
		pattern = "%s"
	}

	task := req.Task
	if task == "" {
		task = "default_task"
	}

	resp := workerResponse{
		PatternKey: pattern,
		Status:     "ok",
		Output:     fmt.Sprintf("[standalone-worker:%%s] processed task: %%s (params_count=%%d)", pattern, task, len(req.Params)),
	}
	_ = json.NewEncoder(os.Stdout).Encode(resp)
}
`, patternKey, cleanKey, cleanKey, cleanKey)

	if err := os.WriteFile(srcPath, []byte(workerSource), 0o644); err != nil {
		return nil, fmt.Errorf("write generated worker source: %w", err)
	}

	buildCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	buildCmd := exec.CommandContext(buildCtx, "go", "build", "-o", binPath, srcPath)
	var buildStderr bytes.Buffer
	buildCmd.Stderr = &buildStderr
	if err := buildCmd.Run(); err != nil {
		return nil, fmt.Errorf("compile generated worker: %w: %s", err, buildStderr.String())
	}

	return &CompiledWorker{
		patternKey: patternKey,
		binaryPath: binPath,
		timeout:    5 * time.Second,
	}, nil
}

// TODO(evolution):
// 1. Protobuf contract: For typed worker/microservice RPC, generate a pattern-scoped
//    .proto schema during synthesis, run `protoc` to produce Go stubs, and serve
//    the compiled worker over gRPC/RPC instead of CLI stdout alone.
// 2. Production containerization: Generate a multi-stage Dockerfile alongside the
//    worker source, build a versioned container image in an isolated build pipeline,
//    and register its network endpoint in the routing table after health checks.
// 3. Governance & studio mode: Generate a synthesis/verification report and require
//    explicit Administrator approval before promoting workers into a production studio mode.
