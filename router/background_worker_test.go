package router

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSynthesizerBackgroundBuildAndCompiledWorkerExecution(t *testing.T) {
	t.Setenv("ENABLE_COMPILED_WORKER", "true")

	ctx := context.Background()
	synth := NewSynthesizer(nil)
	pattern := "sql_join_waiters_receipts"
	task := "SELECT w.waiter_name, SUM(r.total) AS total_tips FROM receipts r JOIN waiters w ON r.waiter_id = w.id GROUP BY w.waiter_name ORDER BY total_tips DESC LIMIT 1;"
	tmpDir := t.TempDir()
	synth.workersDir = tmpDir

	h1, err := synth.SynthesizeAndSpawn(ctx, pattern, task)
	if err != nil {
		t.Fatalf("hit #1 failed: %v", err)
	}
	if h1 == nil {
		t.Fatal("expected non-nil handler on hit #1")
	}

	h2, err := synth.SynthesizeAndSpawn(ctx, pattern, task)
	if err != nil {
		t.Fatalf("hit #2 failed: %v", err)
	}
	if h2 == nil {
		t.Fatal("expected non-nil handler on hit #2")
	}

	binPath := filepath.Join(tmpDir, pattern, "worker")
	// binPath := filepath.Join(".generated_workers", pattern, "worker")
	deadline := time.Now().Add(15 * time.Second)
	var ready bool
	for time.Now().Before(deadline) {
		if info, statErr := os.Stat(binPath); statErr == nil && !info.IsDir() && info.Size() > 0 {
			ready = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("compiled worker binary was not created in time at %s", binPath)
	}

	h3, err := synth.SynthesizeAndSpawn(ctx, pattern, task)
	if err != nil {
		t.Fatalf("hit #3 failed: %v", err)
	}
	if h3 == nil {
		t.Fatal("expected non-nil handler on hit #3")
	}

	out, err := h3.Execute(ctx, task)
	if err != nil {
		if strings.Contains(err.Error(), "database connection is not initialized") {
			t.Skipf("skipping direct SQL execution without live DB in unit test; binary built at %s", binPath)
		}
		t.Fatalf("compiled worker Execute failed on hit #3: %v", err)
	}
	if strings.TrimSpace(out) == "" {
		t.Fatal("expected non-empty output from worker on hit #3")
	}
}

func TestSynthesizerConcurrentHitsRaceSafe(t *testing.T) {
	t.Setenv("ENABLE_COMPILED_WORKER", "true")

	ctx := context.Background()
	synth := NewSynthesizer(nil)
	pattern := "concurrent_waiters_tips"
	task := "SELECT waiter_name, SUM(total) FROM receipts GROUP BY waiter_name"

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			handler, err := synth.SynthesizeAndSpawn(ctx, pattern, task)
			if err != nil {
				t.Errorf("concurrent SynthesizeAndSpawn failed: %v", err)
				return
			}
			if handler == nil {
				t.Error("expected non-nil handler")
			}
		}()
	}
	wg.Wait()
}
