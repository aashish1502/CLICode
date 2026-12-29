package models

import (
	"maps"
	"time"
)

// Drafts is the work on one problem that the user has not saved.
type Drafts struct {
	Code  map[string]string // by language
	Tests map[int]TestCase  // changed test cases, by position
}

// Equal reports whether two sets of drafts hold the same work.
func (d Drafts) Equal(other Drafts) bool {
	return maps.Equal(d.Code, other.Code) && maps.Equal(d.Tests, other.Tests)
}

// DraftInfo describes one draft without its contents, for listing.
type DraftInfo struct {
	ProblemID int
	Title     string // empty if the problem has left the catalog
	Language  string // empty for test case edits
	UpdatedAt time.Time
}
