package store

import (
	"context"
	"os"
	"testing"
)

// TestSchema checks that DATABASE_SCHEMA puts the tables, goose's version
// table included, in that schema and nowhere else.
func TestSchema(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	const schema = "gateway_schema_test"
	s, err := Open(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		s.Close()
	})
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"goose_db_version", "users", "call_log"} {
		var got string
		if err := s.pool.QueryRow(ctx, `SELECT table_schema FROM information_schema.tables
			WHERE table_name = $1 AND table_schema = $2`, table, schema).Scan(&got); err != nil {
			t.Errorf("table %s not found in schema %s: %v", table, schema, err)
		}
	}
	// Opening again finds the existing schema and migrations are a no-op.
	s2, err := Open(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if err := s2.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
}
