package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aashish1502/clicode/data"
)

func TestTheRepeatedDescriptionIsFixedInExistingDatabases(t *testing.T) {
	const once = "Given a binary tree, determine if it is height-balanced.\n\nA height-balanced binary tree is one."
	ctx := context.Background()
	for name, tt := range map[string]struct{ before, want string }{
		"repeated":      {once + "\n Given a binary tree, determine" + strings.Repeat("\n"+once, 50), once},
		"already right": {once, once},
		"other text":    {"From the server", "From the server"},
	} {
		t.Run(name, func(t *testing.T) {
			db, err := Open(filepath.Join(t.TempDir(), "clicode.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := db.Seed(ctx, data.Problems()); err != nil {
				t.Fatal(err)
			}
			if err := db.SaveSolution(ctx, 110, "go", "my code"); err != nil {
				t.Fatal(err)
			}
			if _, err := db.db.Exec("UPDATE problems SET description = ? WHERE id = 110", tt.before); err != nil {
				t.Fatal(err)
			}
			fix, err := migrationFiles.ReadFile("migrations/0003_repeated_description.sql")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.db.Exec(string(fix)); err != nil {
				t.Fatal(err)
			}
			p, err := db.Problem(ctx, 110)
			if err != nil {
				t.Fatal(err)
			}
			if p.Description != tt.want {
				t.Errorf("description = %q, want %q", p.Description, tt.want)
			}
			if s, _ := db.Solutions(ctx, 110); s["go"] != "my code" {
				t.Errorf("the saved solution is now %q", s["go"])
			}
		})
	}
}

func TestSampleProblemsNameNoOtherSite(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "clicode.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Seed(ctx, data.Problems()); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		items, err := db.List(ctx)
		if err != nil || len(items) == 0 {
			t.Fatalf("%s: %d problems, %v", when, len(items), err)
		}
		for _, p := range items {
			if p.Platform != "Sample" || p.Url != "" {
				t.Errorf("%s: problem %d is from %q, %q", when, p.Id, p.Platform, p.Url)
			}
		}
	}
	check("new database")

	// An older database, with work in it.
	if err := db.SaveSolution(ctx, 1, "go", "my code"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.Exec("UPDATE problems SET platform = 'LeetCode', url = 'https://example.com'"); err != nil {
		t.Fatal(err)
	}
	fix, err := migrationFiles.ReadFile("migrations/0005_sample_problems.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.Exec(string(fix)); err != nil {
		t.Fatal(err)
	}
	check("older database")
	if s, _ := db.Solutions(ctx, 1); s["go"] != "my code" {
		t.Errorf("the saved solution is now %q", s["go"])
	}
}
