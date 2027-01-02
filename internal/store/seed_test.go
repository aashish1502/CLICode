package store

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/aashish1502/clicode/internal/models"
)

func seedFiles(title string) fstest.MapFS {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"problems_list.json": file(`[{"id":1,"title":"` + title + `"},{"id":2,"title":"` + title + `"}]`),
		"1.json":             file(`{"id":1,"title":"` + title + `","testCases":[{"input":"` + title + `"}]}`),
		"2.json":             file(`{"id":2,"title":"` + title + `"}`),
	}
}

func TestAnUpdateReplacesTheBuiltInProblemsOnly(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	title := func(id int) string {
		t.Helper()
		p, err := db.Problem(ctx, id)
		must(err)
		return p.Title
	}
	must(db.Seed(ctx, seedFiles("old")))

	// Work on problem 1, and a newer problem 2 from the server.
	drafts := models.Drafts{
		Code:  map[string]string{"go": "draft"},
		Tests: map[int]models.TestCase{0: {Input: "mine"}},
	}
	at := models.Position{Line: 3, Col: 2, Scroll: 1}
	must(db.SaveSolution(ctx, 1, "python", "saved"))
	run, err := db.StartRun(ctx, 1)
	must(err)
	must(db.SaveDrafts(ctx, run, 1, drafts))
	must(db.SavePositions(ctx, 1, map[string]models.Position{"go": at}))
	must(db.PutDownload(ctx, &models.Download{Problem: models.Problem{ID: 2, Title: "from the server"}, Epoch: "a", Version: 1}))

	must(db.ApplyIndex(ctx, models.IndexPage{Epoch: "a", Cursor: 1, Problems: []models.IndexEntry{{ID: 2, Version: 1, Title: "from the server"}}}))

	must(db.Seed(ctx, seedFiles("new")))
	if title(1) != "new" || title(2) != "from the server" {
		t.Errorf("titles are %q and %q", title(1), title(2))
	}
	if p, _ := db.Problem(ctx, 1); len(p.TestCases) != 1 || p.TestCases[0].Input != "new" {
		t.Errorf("tests are %+v", p.TestCases)
	}
	if s, err := db.Solutions(ctx, 1); err != nil || s["python"] != "saved" {
		t.Errorf("solutions: %v, %v", s, err)
	}
	if d, err := db.Drafts(ctx, 1); err != nil || !d.Equal(drafts) {
		t.Errorf("drafts: %+v, %v", d, err)
	}
	if p, err := db.Positions(ctx, 1); err != nil || p["go"] != at {
		t.Errorf("positions: %v, %v", p, err)
	}

	// The same files again are not even read into the catalog.
	if _, err := db.db.Exec("UPDATE problems SET title = 'untouched' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	must(db.Seed(ctx, seedFiles("new")))
	if title(1) != "untouched" {
		t.Error("the same built-in problems were written twice")
	}
}
