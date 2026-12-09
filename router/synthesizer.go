package router

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"smolagent-go-workers/workers"
)

type backgroundBuildState string

const (
	buildStateIdle    backgroundBuildState = "idle"
	buildStateRunning backgroundBuildState = "running"
	buildStateReady   backgroundBuildState = "ready"
	buildStateFailed  backgroundBuildState = "failed"
)

// Synthesizer handles Cold Path worker synthesis for unknown or recurring task patterns.
type Synthesizer struct {
	db          *sql.DB
	httpClient  *http.Client
	mu          sync.Mutex
	hitCount    map[string]int
	inFlight    map[string]bool
	buildStates map[string]backgroundBuildState
	workersDir  string
}

func defaultWorkersDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return ".generated_workers"
	}

	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return filepath.Join(dir, ".generated_workers")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ".generated_workers"
		}
		dir = parent
	}
}

func (s *Synthesizer) getWorkersDir() string {
	if s.workersDir != "" {
		return s.workersDir
	}
	return defaultWorkersDir()
}

// NewSynthesizer initializes a new Synthesizer with access to the shared database.
func NewSynthesizer(db *sql.DB) *Synthesizer {
	return &Synthesizer{
		db: db,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		hitCount:    make(map[string]int),
		inFlight:    make(map[string]bool),
		buildStates: make(map[string]backgroundBuildState),
	}
}

// SynthesizeAndSpawn resolves a worker for the given pattern.
// By default, it uses a deterministic local stub to keep tests and local runs fast and stable.
// Set USE_REAL_LLM=true (and LLM_API_KEY) to test a live LLM HTTP call.
func (s *Synthesizer) SynthesizeAndSpawn(ctx context.Context, patternKey string, task string) (WorkerHandler, error) {
	fmt.Printf("   -> [Synthesizer] Analyzing pattern '%s'...\n", patternKey)

	s.mu.Lock()
	if s.hitCount == nil {
		s.hitCount = make(map[string]int)
	}
	if s.buildStates == nil {
		s.buildStates = make(map[string]backgroundBuildState)
	}
	s.hitCount[patternKey]++
	hits := s.hitCount[patternKey]
	state := s.buildStates[patternKey]
	s.mu.Unlock()

	if strings.EqualFold(os.Getenv("ENABLE_COMPILED_WORKER"), "true") {
		if hits == 2 {
			s.triggerBackgroundWorkerBuild(ctx, patternKey)
		}
		if hits >= 3 && state == buildStateReady {
			compiledWorker, err := GenerateAndCompileWorker(ctx, s.getWorkersDir(), patternKey)
			if err == nil {
				fmt.Printf("   -> [Synthesizer] Compiled standalone worker ready for recurring pattern: %s (hit #%d)\n", patternKey, hits)
				return compiledWorker, nil
			}
			fmt.Printf("   -> [Synthesizer] Compiled worker fallback (%v), using SQLWorker\n", err)
			return workers.NewSQLWorker(s.db), nil
		}
	} else if strings.EqualFold(os.Getenv("USE_REAL_LLM"), "true") {
		if err := s.callRealLLM(ctx, patternKey, task); err != nil {
			fmt.Printf("   -> [Synthesizer] Live LLM call fallback (%v), using SQLWorker\n", err)
		}
	} else {
		// Local deterministic stub kept enabled by default for stability, speed, and zero network flakiness.
		time.Sleep(500 * time.Millisecond)
	}

	fmt.Printf("   -> [Synthesizer] Worker ready for pattern: %s (hit #%d)\n", patternKey, hits)
	return workers.NewSQLWorker(s.db), nil
}

// triggerBackgroundWorkerBuild compiles a standalone worker asynchronously on the 2nd hit
// so the current request returns immediately without blocking on `go build`.
func (s *Synthesizer) triggerBackgroundWorkerBuild(ctx context.Context, patternKey string) {
	s.mu.Lock()
	if s.inFlight == nil {
		s.inFlight = make(map[string]bool)
	}
	if s.buildStates == nil {
		s.buildStates = make(map[string]backgroundBuildState)
	}
	if s.inFlight[patternKey] || s.buildStates[patternKey] == buildStateReady {
		s.mu.Unlock()
		return
	}
	s.inFlight[patternKey] = true
	s.buildStates[patternKey] = buildStateRunning
	s.mu.Unlock()

	fmt.Printf("   -> [Synthesizer] Scheduling background worker build for pattern: %s\n", patternKey)

	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.inFlight, patternKey)
			s.mu.Unlock()
		}()

		buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
		defer cancel()

		if _, err := GenerateAndCompileWorker(buildCtx, s.getWorkersDir(), patternKey); err != nil {
			s.mu.Lock()
			s.buildStates[patternKey] = buildStateFailed
			s.mu.Unlock()
			fmt.Printf("   -> [Synthesizer] Background worker build failed for %s: %v\n", patternKey, err)
			return
		}

		s.mu.Lock()
		s.buildStates[patternKey] = buildStateReady
		s.mu.Unlock()
		fmt.Printf("   -> [Synthesizer] Background worker binary ready for pattern: %s\n", patternKey)
	}()
}

type chatCompletionRequest struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// callRealLLM sends a chat completion request with a strict timeout.
// Keep this disabled by default in CI/tests for deterministic execution.
func (s *Synthesizer) callRealLLM(ctx context.Context, patternKey string, task string) error {
	apiKey := os.Getenv("LLM_API_KEY")
	if apiKey == "" {
		return fmt.Errorf("LLM_API_KEY is not set")
	}

	endpoint := os.Getenv("LLM_ENDPOINT")
	if endpoint == "" {
		endpoint = "https://api.openai.com/v1/chat/completions"
	}

	model := os.Getenv("LLM_MODEL")
	if model == "" {
		model = "gpt-4o-mini"
	}

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	payload := chatCompletionRequest{
		Model: model,
		Messages: []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}{
			{
				Role:    "system",
				Content: "You analyze recurring task patterns and SQL/data workflows to synthesize dedicated workers.",
			},
			{
				Role:    "user",
				Content: fmt.Sprintf("Pattern: %s\nTask:\n%s", patternKey, task),
			},
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal request payload: %w", err)
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("build HTTP request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("LLM HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read LLM response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("LLM API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed chatCompletionResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return fmt.Errorf("decode LLM response: %w", err)
	}

	if len(parsed.Choices) > 0 {
		fmt.Printf("   -> [Synthesizer] LLM reasoning summary: %s\n", strings.TrimSpace(parsed.Choices[0].Message.Content))
	}

	return nil
}
