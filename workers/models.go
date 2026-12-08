package workers

// Message represents a single entry in the agent's memory stack.
type Message struct {
	Role    string // "user", "assistant", or "tool"
	Content string
}

// Step captures a single iteration of the agent's reasoning loop (ReAct pattern).
type Step struct {
	Thought     string
	Action      string
	Observation string
}

// Receipt represents the financial transaction record structure from the SQL example.
type Receipt struct {
	ID       int     `json:"id"`
	WaiterID int     `json:"waiter_id"`
	Total    float64 `json:"total"`
}

// Waiter represents the staff record structure linked to receipts.
type Waiter struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}