package models

// IndexPage is one reply to "what changed since I last asked?".
type IndexPage struct {
	Epoch    string       `json:"epoch"`  // names the server's database
	Cursor   int64        `json:"cursor"` // how far this page goes
	More     bool         `json:"more"`
	Reset    bool         `json:"reset"` // the epoch asked with is no longer used
	Problems []IndexEntry `json:"problems"`
}

// IndexEntry is enough of a problem to list it and search for it.
type IndexEntry struct {
	ID         int      `json:"id"`
	Version    int64    `json:"version"`
	Title      string   `json:"title"`
	Difficulty string   `json:"difficulty"`
	Platform   string   `json:"platform"`
	Tags       []string `json:"tags"`
	URL        string   `json:"url"`
	Withdrawn  bool     `json:"withdrawn"`
}

// Download is a full problem from the server.
type Download struct {
	Problem
	Epoch   string `json:"epoch"`
	Version int64  `json:"version"`
}

// Copy is what this computer has of a problem's text.
type Copy int

const (
	CopyCurrent   Copy = iota
	CopyOutdated       // the server has a newer one
	CopyMissing        // listed, but never downloaded or since dropped
	CopyWithdrawn      // not here, and no longer offered
)
