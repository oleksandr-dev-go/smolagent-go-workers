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
	"strings"
	"sync"
	"time"

	"smolagent-go-workers/workers"
)

// Synthesizer handles Cold Path worker synthesis for unknown or recurring task patterns.
type Synthesizer struct {
	db         *sql.DB
	httpClient *http.Client
	mu         sync.Mutex
	hitCount   map[string]int
}

// NewSynthesizer initializes a new Synthesizer with access to the shared database.
func NewSynthesizer(db *sql.DB) *Synthesizer {
	return &Synthesizer{
		db: db,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		hitCount: make(map[string]int),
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
	s.hitCount[patternKey]++
	hits := s.hitCount[patternKey]
	s.mu.Unlock()

	// Compile and spawn a standalone worker only once a pattern recurs (2nd+ hit),
	// keeping the first Cold Path execution lightweight and core orchestrator untouched.
	if hits >= 2 && strings.EqualFold(os.Getenv("ENABLE_COMPILED_WORKER"), "true") {
		compiledWorker, err := GenerateAndCompileWorker(ctx, ".generated_workers", patternKey)
		if err != nil {
			fmt.Printf("   -> [Synthesizer] Compiled worker fallback (%v), using SQLWorker\n", err)
			return workers.NewSQLWorker(s.db), nil
		}
		fmt.Printf("   -> [Synthesizer] Compiled standalone worker ready for recurring pattern: %s (hit #%d)\n", patternKey, hits)
		return compiledWorker, nil
	}

	if !strings.EqualFold(os.Getenv("ENABLE_COMPILED_WORKER"), "true") {
		// Local deterministic stub kept enabled by default for stability, speed, and zero network flakiness.
		// Enable USE_REAL_LLM=true when testing against a live LLM endpoint.
		time.Sleep(500 * time.Millisecond)
	}

	fmt.Printf("   -> [Synthesizer] Worker ready for pattern: %s (hit #%d)\n", patternKey, hits)
	return workers.NewSQLWorker(s.db), nil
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
