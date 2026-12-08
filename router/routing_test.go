package router

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
)

// mockWorker implements WorkerHandler for deterministic testing.
type mockWorker struct {
	response string
}

func (m *mockWorker) Execute(ctx context.Context, task string) (string, error) {
	return m.response, nil
}

func TestRouter_HotAndColdPath(t *testing.T) {
	ctx := context.Background()
	var synthesisCalls int32

	mockSynth := func(ctx context.Context, patternKey string, task string) (WorkerHandler, error) {
		atomic.AddInt32(&synthesisCalls, 1)
		return &mockWorker{response: "mocked_sql_result"}, nil
	}

	r := NewRouter(mockSynth)
	pattern := "test_sql_pattern"
	query := "SELECT * FROM receipts;"

	// 1. First execution -> must hit Cold Path
	res1, err := r.Route(ctx, pattern, query)
	if err != nil {
		t.Fatalf("unexpected error on first call: %v", err)
	}
	if res1 != "mocked_sql_result" {
		t.Errorf("expected 'mocked_sql_result', got '%s'", res1)
	}
	if atomic.LoadInt32(&synthesisCalls) != 1 {
		t.Errorf("expected 1 synthesis call on Cold Path, got %d", synthesisCalls)
	}

	// 2. Second execution -> must hit Hot Path (0 additional synthesis calls)
	res2, err := r.Route(ctx, pattern, query)
	if err != nil {
		t.Fatalf("unexpected error on second call: %v", err)
	}
	if res2 != "mocked_sql_result" {
		t.Errorf("expected 'mocked_sql_result', got '%s'", res2)
	}
	if atomic.LoadInt32(&synthesisCalls) != 1 {
		t.Errorf("expected synthesis calls to remain 1 on Hot Path, got %d", synthesisCalls)
	}
}

func TestRouter_ConcurrentHotPath(t *testing.T) {
	ctx := context.Background()

	mockSynth := func(ctx context.Context, patternKey string, task string) (WorkerHandler, error) {
		return &mockWorker{response: "ok"}, nil
	}

	r := NewRouter(mockSynth)
	pattern := "concurrent_pattern"

	// Warm up the cache via Cold Path
	_, _ = r.Route(ctx, pattern, "SELECT 1;")

	// Run 50 concurrent requests on Hot Path
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := r.Route(ctx, pattern, "SELECT 1;")
			if err != nil || res != "ok" {
				t.Errorf("concurrent execution failed: res=%s, err=%v", res, err)
			}
		}()
	}
	wg.Wait()
}