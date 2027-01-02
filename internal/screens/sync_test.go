package screens

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/api/apitest"
	"github.com/aashish1502/clicode/internal/config"
	"github.com/aashish1502/clicode/internal/models"
)

// online starts the app with a server, and lets the first check for changes
// finish.
func online(t *testing.T, s *apitest.Server) Router {
	t.Helper()
	setHome(t, t.TempDir())
	cfg := config.Default()
	cfg.APIURL = s.URL
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	r := newRouterSharingHome(t)
	r, _ = send(t, r, tea.WindowSizeMsg{Width: 100, Height: 30})
	r = do(t, r, SyncMsg{})
	return do(t, do(t, r, NavigateToMenuMsg{}), NavigateToProblemListMsg{})
}

// do sends a message and runs everything it leads to.
func do(t *testing.T, r Router, msg tea.Msg) Router {
	t.Helper()
	r, cmd := send(t, r, msg)
	return settle(t, r, cmd)
}

func open(t *testing.T, r Router, id int) Router {
	t.Helper()
	return do(t, r, NavigateToProblemMsg{ProblemID: id})
}

func shows(t *testing.T, r Router, want ...string) {
	t.Helper()
	view := ansi.Strip(r.View())
	for _, w := range want {
		not := strings.HasPrefix(w, "!")
		if strings.Contains(view, strings.TrimPrefix(w, "!")) == not {
			t.Errorf("want %q in:\n%s", w, view)
		}
	}
	wantExactSize(t, "screen", r.View(), r.width, r.height)
}

func TestProblemsComeFromTheServer(t *testing.T) {
	s := apitest.New(t)
	s.Put(1000, "From Afar", "Some text.")
	r := online(t, s)
	shows(t, r, "From Afar", "12 problems", "R REFRESH")
	s.Requests()

	r, cmd := send(t, r, NavigateToProblemMsg{ProblemID: 1000})
	shows(t, r, "From Afar", "Downloading the problem")
	r = settle(t, r, cmd)
	shows(t, r, "Some text.", "def stub_of_1000", "!OUT OF DATE", "!Downloading")
	if got := s.Requests(); len(got) != 1 {
		t.Errorf("asked for %v", got)
	}

	// It is here now, and up to date.
	r = open(t, do(t, r, NavigateBackMsg{}), 1000)
	shows(t, r, "Some text.")
	r.stack.drop(problemKey(1000))
	if got := s.Requests(); len(got) != 0 {
		t.Errorf("asked again for %v", got)
	}
}

func TestLeavingDuringADownload(t *testing.T) {
	s := apitest.New(t)
	s.Put(1000, "From Afar", "Some text.")
	r := online(t, s)
	r, cmd := send(t, r, NavigateToProblemMsg{ProblemID: 1000})
	r = do(t, r, key("i")) // does nothing yet
	r = do(t, r, key("q"))
	shows(t, r, "12 problems")
	r = settle(t, r, cmd) // arrives behind the list
	s.Requests()
	r = open(t, r, 1000)
	shows(t, r, "Some text.")
	if got := s.Requests(); len(got) != 0 {
		t.Errorf("downloaded twice: %v", got)
	}
}

func TestWithoutTheServer(t *testing.T) {
	s := apitest.New(t)
	s.Put(1, "Pair With a Total", "Newer text.")
	s.Put(1000, "From Afar", "Some text.")
	r := online(t, s)
	s.SetDown(true)

	r = open(t, r, 1) // the app has a copy of its own
	shows(t, r, "gift card", "OUT OF DATE", "R DOWNLOAD")

	r = open(t, do(t, r, NavigateBackMsg{}), 1000)
	shows(t, r, "The text of this problem is not on", "the server cannot be", "R DOWNLOAD", "!OUT OF DATE")
	r = typeCode(t, do(t, do(t, r, key("l")), key("enter")), "mine = 1 ")
	r, _ = send(t, r, key("ctrl+w"))

	// The code is there after the text arrives.
	s.SetDown(false)
	r = do(t, r, key("R"))
	shows(t, r, "Some text.", "mine = 1", "UNSAVED", "!The text of this")
	if p := problemOnScreen(t, r); !strings.Contains(p.codeEditor.Value(), "mine = 1") || p.canReload() {
		t.Errorf("after downloading: %q", p.codeEditor.Value())
	}
}

func TestEditedTestsSurviveWithoutTheText(t *testing.T) {
	s := apitest.New(t)
	s.Put(1000, "From Afar", "Some text.")
	r := online(t, s)
	edits := models.Drafts{Tests: map[int]models.TestCase{0: {Input: "mine"}}}
	if err := r.data.SaveDrafts(context.Background(), 1000, edits); err != nil {
		t.Fatal(err)
	}
	s.SetDown(true)
	r = tick(t, open(t, r, 1000))
	if got := storedDrafts(t, r, 1000); !got.Equal(edits) {
		t.Errorf("stored %+v", got)
	}
	s.SetDown(false)
	r = do(t, r, key("R"))
	if got := problemOnScreen(t, r).tests.test(0).Input; got != "mine" {
		t.Errorf("the test is %q", got)
	}
}

func TestAnOpenProblemDoesNotChangeByItself(t *testing.T) {
	s := apitest.New(t)
	s.Put(1000, "From Afar", "Old text.")
	r := open(t, online(t, s), 1000)
	r = typeCode(t, do(t, do(t, r, key("l")), key("enter")), "mine = 1 ")
	s.Put(1000, "From Afar", "New text.")
	r = do(t, r, SyncMsg{})
	shows(t, r, "Old text.", "OUT OF DATE", "mine = 1")

	r = do(t, r, NavigateBackMsg{})
	r = open(t, r, 1000)
	shows(t, r, "New text.", "mine = 1", "!OUT OF DATE")
}

// The code could not be stored, so the screen is the only place that has it.
func TestReopeningNeverDropsWorkThatIsNotStored(t *testing.T) {
	s := apitest.New(t)
	s.Put(1000, "From Afar", "Old text.")
	r := open(t, online(t, s), 1000)
	r.data = countingDrafts{r.data, new(int), errWriteFailed}
	r = typeCode(t, do(t, do(t, r, key("l")), key("enter")), "mine = 1 ")
	s.Put(1000, "From Afar", "New text.")
	r = do(t, r, SyncMsg{})
	r = do(t, r, ReloadProblemMsg{ProblemID: 1000})
	shows(t, r, "Old text.", "mine = 1")
	r = open(t, do(t, r, NavigateBackMsg{}), 1000)
	shows(t, r, "Old text.", "mine = 1")
}

func TestAProblemOnScreenKeepsTextThatWasDropped(t *testing.T) {
	s := apitest.New(t)
	for id := 1000; id < 1007; id++ {
		s.Put(id, "From Afar", fmt.Sprint("Text ", id))
	}
	r := online(t, s)
	for id := 1000; id < 1007; id++ {
		r = do(t, open(t, r, id), NavigateBackMsg{})
	}
	s.SetDown(true)
	shows(t, open(t, r, 1000), "Text 1000") // still in memory
}

func TestRefreshingTheList(t *testing.T) {
	s := apitest.New(t)
	s.Put(1000, "From Afar", "Some text.")
	r := online(t, s)
	r = do(t, do(t, do(t, r, key("/")), key("afar")), key("enter"))
	s.Put(999, "Also Afar", "Some text.")

	r, cmd := send(t, r, key("R"))
	r, cmd = send(t, r, cmd())
	shows(t, r, "CHECKING FOR CHANGES")
	r = settle(t, r, cmd)
	shows(t, r, "Also Afar", "2 of 13 problems", "UP TO DATE")
	if id := visible(t, r).(ProblemListScreen); id.shown[id.cursor].Id != 1000 {
		t.Errorf("the cursor moved to %d", id.shown[id.cursor].Id)
	}

	s.SetDown(true)
	shows(t, do(t, r, SyncMsg{}), "!NOT REACHED")
	r = do(t, r, key("R"))
	shows(t, r, "SERVER NOT REACHED", "From Afar")
	shows(t, do(t, r, key("j")), "!NOT REACHED")
}

func TestOpeningTheListChecksNowAndThen(t *testing.T) {
	s := apitest.New(t)
	r := online(t, s)
	s.Requests()
	r = do(t, do(t, r, NavigateBackMsg{}), NavigateToProblemListMsg{})
	if got := s.Requests(); len(got) != 0 {
		t.Errorf("asked for %v right after checking", got)
	}
	r.syncedAt = time.Now().Add(-syncEvery - time.Second)
	r = do(t, do(t, r, NavigateBackMsg{}), NavigateToProblemListMsg{})
	if got := s.Requests(); len(got) != 1 {
		t.Errorf("asked for %v, want the index", got)
	}
}

func TestServerScreensFitAnyTerminal(t *testing.T) {
	s := apitest.New(t)
	s.Put(1, strings.Repeat("Long title ", 20), "Newer text.")
	s.Put(1000, strings.Repeat("Long title ", 20), "Some text.")
	r := online(t, s)
	s.SetDown(true)
	for _, size := range [][2]int{{20, 6}, {40, 12}, {79, 24}, {80, 24}, {200, 60}} {
		r, _ := send(t, r, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, id := range []int{1, 1000} {
			waiting, cmd := send(t, r, NavigateToProblemMsg{ProblemID: id})
			shows(t, waiting)
			r = settle(t, waiting, cmd)
			shows(t, r)
			r.stack.pop()
			r.stack.drop(problemKey(id))
		}
	}
}

func TestOfflineThereIsNothingToRefresh(t *testing.T) {
	r := newTestRouter(t)
	r = do(t, do(t, r, NavigateToMenuMsg{}), NavigateToProblemListMsg{})
	before := r.View()
	if r = do(t, r, key("R")); r.View() != before || strings.Contains(before, "REFRESH") {
		t.Error("R does something without a server")
	}
}
