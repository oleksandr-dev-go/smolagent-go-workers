package router

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

var safePatternRegex = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// CompiledWorker executes a standalone compiled Go worker binary for a recurring pattern.
type CompiledWorker struct {
	patternKey string
	binaryPath string
	timeout    time.Duration
}

// Execute runs the standalone compiled worker binary as an isolated process.
func (w *CompiledWorker) Execute(ctx context.Context, input string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, w.binaryPath, input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("compiled worker failed (%w): %s", err, stderr.String())
	}

	return stdout.String(), nil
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

	// Generated standalone worker source code with English comments.
	// In the next iteration, an LLM can synthesize domain-specific logic here.
	workerSource := fmt.Sprintf(`package main

import (
	"fmt"
	"os"
	"strings"
)

// Standalone worker generated for recurring pattern: %s.
// Core orchestrator code remains untouched (Zero Core Impact).
func main() {
	payload := strings.Join(os.Args[1:], " ")
	if payload == "" {
		payload = "default_task"
	}
	fmt.Printf("[standalone-worker:%s] processed: %%s\n", payload)
}
`, patternKey, cleanKey)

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
