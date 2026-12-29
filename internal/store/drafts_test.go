package store

import (
	"context"
	"path/filepath"
	"testing"

	"database/sql"

	"github.com/aashish1502/clicode/internal/models"
)

func someDrafts() models.Drafts {
	return models.Drafts{
		Code:  map[string]string{"python": "half a thought", "go": ""},
		Tests: map[int]models.TestCase{1: {Input: "9", ExpectedOutput: "8"}},
	}
}

func wantDrafts(t *testing.T, db *DB, problemID int, want models.Drafts) {
	t.Helper()
	got, err := db.Drafts(context.Background(), problemID)
	if err != nil {
		t.Fatalf("Drafts: %v", err)
	}
	if !got.Equal(want) {
		t.Errorf("drafts for problem %d = %+v, want %+v", problemID, got, want)
	}
}

func TestDraftsRoundTripAndAreReplacedWhole(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	for _, id := range []int{1, 2} {
		if err := db.SaveDrafts(ctx, 1, id, someDrafts()); err != nil {
			t.Fatalf("SaveDrafts: %v", err)
		}
	}
	wantDrafts(t, db, 1, someDrafts())

	fewer := models.Drafts{Code: map[string]string{"go": "x"}}
	if err := db.SaveDrafts(ctx, 1, 1, fewer); err != nil {
		t.Fatalf("SaveDrafts: %v", err)
	}
	wantDrafts(t, db, 1, fewer)
	wantDrafts(t, db, 2, someDrafts())
}

func TestSavingASolutionClearsOnlyItsOwnDraft(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	if err := db.SaveDrafts(ctx, 1, 1, someDrafts()); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveSolution(ctx, 1, "python", "done"); err != nil {
		t.Fatal(err)
	}
	want := someDrafts()
	delete(want.Code, "python")
	wantDrafts(t, db, 1, want)
}

func TestAFailedSaveKeepsTheDraft(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	if err := db.SaveDrafts(ctx, 1, 1, someDrafts()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.Exec(`CREATE TRIGGER no BEFORE INSERT ON solutions
		BEGIN SELECT RAISE(ABORT, 'no'); END`); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveSolution(ctx, 1, "python", "done"); err == nil {
		t.Fatal("the save should have failed")
	}
	wantDrafts(t, db, 1, someDrafts())
}

func TestAContentRefreshLeavesDraftsAlone(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	if err := db.SaveDrafts(ctx, 1, 1, someDrafts()); err != nil {
		t.Fatal(err)
	}
	if err := db.PutProblem(ctx, sampleProblem()); err != nil {
		t.Fatal(err)
	}
	wantDrafts(t, db, 1, someDrafts())
}

func TestRunsAreRemovedByANormalExit(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	first, err := db.StartRun(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.StartRun(ctx, 200)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.EndRun(ctx, first); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := db.db.QueryRow("SELECT id FROM runs").Scan(&id); err != nil || id != second {
		t.Errorf("run left = %d, %v; want only %d", id, err, second)
	}
}

// A database from the build before drafts existed, with work in it.
func TestUpgradingFromVersionOneKeepsSolutions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if err := applyMigration(old, migrations[0], 1); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec("INSERT INTO solutions VALUES (1, 'go', 'precious', 5)"); err != nil {
		t.Fatal(err)
	}
	old.Close()

	db, err := Open(path)
	if err != nil {
		t.Fatalf("upgrading: %v", err)
	}
	defer db.Close()
	if code, _, err := db.Solution(context.Background(), 1, "go"); err != nil || code != "precious" {
		t.Errorf("solution after upgrade = %q, %v", code, err)
	}
	if err := db.SaveDrafts(context.Background(), 1, 1, someDrafts()); err != nil {
		t.Errorf("drafts do not work after the upgrade: %v", err)
	}
}
