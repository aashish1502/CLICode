package catalog

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aashish1502/clicode/internal/api"
	"github.com/aashish1502/clicode/internal/api/apitest"
	"github.com/aashish1502/clicode/internal/models"
)

var ctx = context.Background()

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func connected(t *testing.T) (*local, *apitest.Server) {
	t.Helper()
	s := apitest.New(t)
	c := openAt(filepath.Join(t.TempDir(), "clicode.db"), s.URL).(*local)
	t.Cleanup(func() { c.Close() })
	return c, s
}

func sync(t *testing.T, c Catalog, want bool) {
	t.Helper()
	if changed, err := c.Sync(ctx); err != nil || changed != want {
		t.Errorf("Sync = %v, %v; want %v", changed, err, want)
	}
}

// server lists what the catalog shows that is not built in, as "id:title".
func server(t *testing.T, c Catalog) string {
	t.Helper()
	items, err := c.List(ctx)
	must(t, err)
	var out []string
	for _, p := range items {
		if p.Id >= 1000 {
			out = append(out, fmt.Sprintf("%d:%s", p.Id, p.Title))
		}
	}
	return strings.Join(out, " ")
}

func wantCopy(t *testing.T, c Catalog, id int, want models.Copy) {
	t.Helper()
	if got, err := c.Copy(ctx, id); err != nil || got != want {
		t.Errorf("copy of %d is %v, %v; want %v", id, got, err, want)
	}
}

func TestSyncFollowsTheServer(t *testing.T) {
	c, s := connected(t)
	s.SetPageSize(2)
	for id := 1000; id < 1005; id++ {
		s.Put(id, "a", "text")
	}
	sync(t, c, true)
	if got := server(t, c); got != "1000:a 1001:a 1002:a 1003:a 1004:a" {
		t.Errorf("listed %q", got)
	}
	if n := len(s.Requests()); n != 3 {
		t.Errorf("%d requests for 3 pages", n)
	}
	sync(t, c, false)
	if n := len(s.Requests()); n != 1 {
		t.Errorf("%d requests when nothing changed", n)
	}

	s.Put(1001, "b", "text")
	s.Withdraw(1000)
	s.Withdraw(1002)
	must(t, c.SaveSolution(ctx, 1002, "go", "mine"))
	sync(t, c, true)
	// 1002 is withdrawn too, but the user has code for it.
	if got := server(t, c); got != "1001:b 1002:a 1003:a 1004:a" {
		t.Errorf("listed %q", got)
	}

	s.Rebuild()
	s.Put(1003, "new", "text")
	sync(t, c, true)
	if got := server(t, c); got != "1002:a 1003:new" {
		t.Errorf("after a new database: %q", got)
	}
	if code, err := c.Solutions(ctx, 1002); err != nil || code["go"] != "mine" {
		t.Errorf("the code became %v, %v", code, err)
	}
	if items, _ := c.List(ctx); len(items) != 11+2 || len(items[12].Tags) != 2 {
		t.Errorf("%d problems listed, the last one with tags %v", len(items), items[len(items)-1].Tags)
	}
}

func TestAnInterruptedSyncContinues(t *testing.T) {
	c, s := connected(t)
	s.Put(1000, "a", "text")
	sync(t, c, true)
	s.SetDown(true)
	s.Put(1001, "b", "text")
	if _, err := c.Sync(ctx); !errors.Is(err, api.ErrUnreachable) {
		t.Errorf("without a server: %v", err)
	}
	s.SetDown(false)
	sync(t, c, true)
	if got := server(t, c); got != "1000:a 1001:b" {
		t.Errorf("listed %q", got)
	}
}

func TestOnlyTheLastFewProblemsAreKept(t *testing.T) {
	c, s := connected(t)
	for id := 1000; id < 1009; id++ {
		s.Put(id, "a", fmt.Sprint("text of ", id))
	}
	sync(t, c, true)
	wantCopy(t, c, 1000, models.CopyMissing)
	for id := 1000; id < 1008; id++ {
		must(t, c.MarkOpened(ctx, id, ""))
		p, err := c.Download(ctx, id)
		must(t, err)
		if p.Description != fmt.Sprint("text of ", id) || len(p.TestCases) != 1 {
			t.Errorf("downloaded %+v", p)
		}
		must(t, c.SaveSolution(ctx, id, "go", fmt.Sprint("code ", id)))
		switch id {
		case 1000:
			must(t, c.SaveDrafts(ctx, id, models.Drafts{Code: map[string]string{"go": "draft"}}))
		case 1001:
			must(t, c.SaveDrafts(ctx, id, models.Drafts{Tests: map[int]models.TestCase{0: {Input: "mine"}}}))
		}
	}
	for id := 1000; id < 1008; id++ {
		want := models.CopyCurrent // the last five, and the two with unsaved work
		if id == 1002 {
			want = models.CopyMissing
		}
		wantCopy(t, c, id, want)
		if code, err := c.Solutions(ctx, id); err != nil || code["go"] != fmt.Sprint("code ", id) {
			t.Errorf("code for %d: %v, %v", id, code, err)
		}
	}
	if p, err := c.Problem(ctx, 1002); err != nil || p.Title != "a" || p.Description != "" || len(p.TestCases) != 0 {
		t.Errorf("a dropped problem: %+v, %v", p, err)
	}
	if got := len(s.Requests()); got != 1+8 {
		t.Errorf("%d requests, want one for the index and one for each problem", got)
	}
}

func TestBuiltInProblemsAreAlwaysThere(t *testing.T) {
	c, s := connected(t)
	wantCopy(t, c, 1, models.CopyCurrent) // the server has not mentioned it
	s.Put(1, "Newer", "newer text")
	sync(t, c, true)
	wantCopy(t, c, 1, models.CopyOutdated)
	_, err := c.Download(ctx, 1)
	must(t, err)
	wantCopy(t, c, 1, models.CopyCurrent)

	// Push it out with newer ones. The text in the app is what is left.
	for id := 1000; id < 1006; id++ {
		s.Put(id, "a", "text")
		must(t, c.MarkOpened(ctx, id, ""))
	}
	sync(t, c, true)
	for id := 1000; id < 1006; id++ {
		_, err := c.Download(ctx, id)
		must(t, err)
	}
	wantCopy(t, c, 1, models.CopyOutdated)
	if p, err := c.Problem(ctx, 1); err != nil || !strings.Contains(p.Description, "gift card") {
		t.Errorf("%+v, %v", p, err)
	}
	s.Withdraw(1)
	s.Withdraw(1000) // dropped, as the sixth
	sync(t, c, true)
	wantCopy(t, c, 1, models.CopyCurrent)
	wantCopy(t, c, 1005, models.CopyCurrent)
	wantCopy(t, c, 1000, models.CopyWithdrawn)
}

func TestWithoutAServerNothingIsAsked(t *testing.T) {
	for _, address := range []string{"", "not an address"} {
		c := openAt(filepath.Join(t.TempDir(), "clicode.db"), address)
		if c.Online() {
			t.Errorf("%q counts as a server", address)
		}
		if _, err := c.Sync(ctx); err == nil {
			t.Error("synced with nothing")
		}
		if _, err := c.Download(ctx, 1); err == nil {
			t.Error("downloaded from nothing")
		}
		c.Close()
	}
}
