package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	// Import pure Go SQLite driver
	_ "modernc.org/sqlite"

	// Import our orchestrator packages
	"smolagent-go-workers/router"
)

func main() {
	ctx := context.Background()
	fmt.Println("🚀 Home Lab: Initializing Go orchestrator core...")

	// 1. Initialize local SQLite database
	db, err := sql.Open("sqlite", "./database.db")
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()

	// 2. Set up initial tables (receipts and waiters)
	if err := setupDatabase(db); err != nil {
		log.Fatalf("Failed to set up database schema: %v", err)
	}

	// 3. Initialize the Synthesizer for Cold Path
	synth := router.NewSynthesizer(db)

	// 4. Initialize the Router with the synthesizer callback
	r := router.NewRouter(synth.SynthesizeAndSpawn)

	// Define pattern and SQL task payload (JOIN query from Smolagents example)
	patternKey := "sql_join_waiters_receipts"
	taskQuery := `
		SELECT w.waiter_name, SUM(r.total) AS total_tips 
		FROM receipts r 
		JOIN waiters w ON r.waiter_id = w.id 
		GROUP BY w.waiter_name 
		ORDER BY total_tips DESC 
		LIMIT 1;
	`

	fmt.Println("\n--- Request 1: First time execution (Cold Path) ---")
	result1, err := r.Route(ctx, patternKey, taskQuery)
	if err != nil {
		log.Fatalf("Execution error: %v", err)
	}
	fmt.Printf("Result:\n%s\n", result1)

	fmt.Println("\n--- Request 2: Repeated pattern execution (Hot Path) ---")
	result2, err := r.Route(ctx, patternKey, taskQuery)
	if err != nil {
		log.Fatalf("Execution error: %v", err)
	}
	fmt.Printf("Result:\n%s\n", result2)

	// Wait briefly for the 2nd hit's background compilation so the 3rd hit can use the binary.
	time.Sleep(1500 * time.Millisecond)

	fmt.Println("\n--- Request 3: Third execution after background build ---")
	res3, err := r.Route(ctx, patternKey, taskQuery)
	if err != nil {
		log.Fatalf("request 3 failed: %v", err)
	}
	fmt.Printf("Result:\n%s\n", res3)

	fmt.Println("✨ Orchestration flow completed successfully with Zero Core Impact!")
}

// setupDatabase creates test tables and seeds sample data.
func setupDatabase(db *sql.DB) error {
	createTablesSQL := `
	CREATE TABLE IF NOT EXISTS receipts (
		id INTEGER PRIMARY KEY,
		waiter_id INTEGER,
		total REAL
	);
	CREATE TABLE IF NOT EXISTS waiters (
		id INTEGER PRIMARY KEY,
		waiter_name TEXT
	);
	`
	if _, err := db.Exec(createTablesSQL); err != nil {
		return err
	}

	_, _ = db.Exec("DELETE FROM receipts; DELETE FROM waiters;")

	_, err := db.Exec(`
		INSERT INTO waiters (id, waiter_name) VALUES (1, 'Corey Johnson'), (2, 'Michael Watts'), (3, 'Margaret James');
		INSERT INTO receipts (id, waiter_id, total) VALUES (1, 1, 45.50), (2, 2, 120.00), (3, 2, 85.20), (4, 3, 30.00);
	`)
	return err
}
