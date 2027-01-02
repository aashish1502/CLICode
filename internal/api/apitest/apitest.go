// Package apitest is a stand-in for the CLICode server.
package apitest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/aashish1502/clicode/internal/models"
)

// Server numbers changes the way the real one does.
type Server struct {
	URL string

	mu       sync.Mutex
	epoch    string
	version  int64
	problems map[int]models.Download
	gone     map[int]int64 // withdrawn problems and the version that did it
	pageSize int
	down     bool
	requests []string
}

func New(t testing.TB) *Server {
	s := &Server{epoch: "first", problems: map[int]models.Download{}, gone: map[int]int64{}, pageSize: 1000}
	h := httptest.NewServer(s)
	t.Cleanup(h.Close)
	s.URL = h.URL
	return s
}

func (s *Server) do(f func()) { s.mu.Lock(); defer s.mu.Unlock(); f() }

// Put adds a problem or replaces it. What its text says is up to the caller.
func (s *Server) Put(id int, title, text string) {
	s.do(func() {
		s.version++
		delete(s.gone, id)
		s.problems[id] = models.Download{Epoch: s.epoch, Version: s.version, Problem: models.Problem{
			ID: id, Title: title, Difficulty: "Easy", Platform: "Sample", Tags: []string{"Array", "Math"}, Description: text,
			Examples:    []models.Example{{Input: "1", Output: "2"}},
			Constraints: []string{"small"},
			TestCases:   []models.TestCase{{Input: "1", ExpectedOutput: "2"}},
			CodeStubs:   map[string]string{"python": "def stub_of_" + strconv.Itoa(id) + "():\n    pass"},
		}}
	})
}

func (s *Server) Withdraw(id int) { s.do(func() { s.version++; s.gone[id] = s.version }) }

// Rebuild starts the numbers again, as a new database does.
func (s *Server) Rebuild() {
	s.do(func() {
		s.epoch, s.version = s.epoch+"+", 0
		s.problems, s.gone = map[int]models.Download{}, map[int]int64{}
	})
}

// SetDown makes every request fail, or work again.
func (s *Server) SetDown(down bool) { s.do(func() { s.down = down }) }

func (s *Server) SetPageSize(n int) { s.do(func() { s.pageSize = n }) }

// Requests returns the paths asked for since the last call.
func (s *Server) Requests() (paths []string) {
	s.do(func() { paths, s.requests = s.requests, nil })
	return paths
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.URL.Path)
	if s.down {
		panic(http.ErrAbortHandler) // hangs up
	}
	if r.URL.Path == "/v1/index" {
		json.NewEncoder(w).Encode(s.index(r))
		return
	}
	id, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/v1/problems/"))
	p, ok := s.problems[id]
	switch {
	case s.gone[id] > 0:
		w.WriteHeader(http.StatusGone)
	case !ok:
		w.WriteHeader(http.StatusNotFound)
	default:
		json.NewEncoder(w).Encode(p)
	}
}

func (s *Server) index(r *http.Request) models.IndexPage {
	q := r.URL.Query()
	cursor, _ := strconv.ParseInt(q.Get("cursor"), 10, 64)
	page := models.IndexPage{Epoch: s.epoch, Problems: []models.IndexEntry{}}
	if q.Get("epoch") != s.epoch {
		page.Reset = q.Get("epoch") != ""
		cursor = 0
	}
	for id, p := range s.problems {
		version := max(p.Version, s.gone[id])
		if version > cursor {
			page.Problems = append(page.Problems, models.IndexEntry{ID: id, Version: version, Title: p.Title,
				Difficulty: p.Difficulty, Platform: p.Platform, Tags: p.Tags, Withdrawn: s.gone[id] > 0})
		}
	}
	slices.SortFunc(page.Problems, func(a, b models.IndexEntry) int { return int(a.Version - b.Version) })
	if len(page.Problems) > s.pageSize {
		page.Problems, page.More = page.Problems[:s.pageSize], true
	}
	page.Cursor = cursor
	if n := len(page.Problems); n > 0 {
		page.Cursor = page.Problems[n-1].Version
	}
	return page
}
