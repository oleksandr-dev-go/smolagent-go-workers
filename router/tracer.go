package router

import (
	"fmt"
	"time"
)

// ExecutionTrace captures telemetry and ReAct steps for an agent execution.
type ExecutionTrace struct {
	PatternKey    string
	PathType      string // "HOT_PATH" or "COLD_PATH"
	Thought       string
	Action        string
	Observation   string
	ExecutionTime time.Duration
}

// Tracer handles structured logging and monitoring of orchestrator runs.
type Tracer struct{}

// NewTracer initializes a new telemetry tracer.
func NewTracer() *Tracer {
	return &Tracer{}
}

// LogTrace prints a formatted, production-grade telemetry log for the execution.
func (t *Tracer) LogTrace(trace ExecutionTrace) {
	fmt.Println("\n================ [ AGENT TRACE REPORT ] ================")
	fmt.Printf("🔍 Pattern Key : %s\n", trace.PatternKey)
	fmt.Printf("⚡ Path Type   : %s\n", trace.PathType)
	fmt.Printf("⏱️  Duration    : %v\n", trace.ExecutionTime)
	fmt.Println("--------------------------------------------------------")
	fmt.Printf("🧠 [Thought]     : %s\n", trace.Thought)
	fmt.Printf("🛠️  [Action]      : %s\n", trace.Action)
	fmt.Printf("📊 [Observation] : \n%s", trace.Observation)
	fmt.Println("========================================================")
}