package models

// Position is a place in a buffer. Everything is counted from 0.
type Position struct {
	Line, Col int
	Scroll    int // the first line on screen
}
