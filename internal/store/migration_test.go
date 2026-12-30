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
