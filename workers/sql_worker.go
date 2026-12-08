package workers

import (
	"context"
	"database/sql"
	"fmt"
)

// SQLWorker implements the WorkerHandler interface for executing SQL-based tasks.
type SQLWorker struct {
	db     *sql.DB
	DBType string
}

// NewSQLWorker initializes a new SQLWorker with an active database connection.
func NewSQLWorker(db *sql.DB) *SQLWorker {
	return &SQLWorker{
		db: db,
	}
}

// Execute runs the provided SQL query or task logic against the database
// and returns the formatted observation result.
func (w *SQLWorker) Execute(ctx context.Context, task string) (string, error) {
	if w.db == nil {
		return "", fmt.Errorf("database connection is not initialized")
	}

	// Executing the given SQL query or task instruction
	rows, err := w.db.QueryContext(ctx, task)
	if err != nil {
		return "", fmt.Errorf("failed to execute SQL task: %w", err)
	}
	defer rows.Close()

	// Fetch column names for formatting output
	columns, err := rows.Columns()
	if err != nil {
		return "", fmt.Errorf("failed to retrieve columns: %w", err)
	}

	var results []string
	results = append(results, fmt.Sprintf("Columns: %v", columns))

	// Iterate through the result set
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return "", fmt.Errorf("failed to scan row: %w", err)
		}

		rowStr := ""
		for i, val := range values {
			if b, ok := val.([]byte); ok {
				rowStr += fmt.Sprintf("%s: %s ", columns[i], string(b))
			} else {
				rowStr += fmt.Sprintf("%s: %v ", columns[i], val)
			}
		}
		results = append(results, rowStr)
	}

	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("row iteration error: %w", err)
	}

	if len(results) == 1 {
		return "Query executed successfully, but returned no rows.", nil
	}

	// Join all retrieved rows into a single observation string
	output := ""
	for _, r := range results {
		output += r + "\n"
	}

	return output, nil
}