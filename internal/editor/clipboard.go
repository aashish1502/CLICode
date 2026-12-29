package editor

import "github.com/atotto/clipboard"

// Clipboard is where yanked text goes and where p reads from. It is an
// interface so tests never touch the real clipboard.
type Clipboard interface {
	Read() (string, error)
	Write(text string) error
}

// SystemClipboard is the operating system's clipboard. Both calls return an
// error where there is none to talk to, such as over SSH; the editor then falls
// back to its own yank buffer.
type SystemClipboard struct{}

func (SystemClipboard) Read() (string, error)   { return clipboard.ReadAll() }
func (SystemClipboard) Write(text string) error { return clipboard.WriteAll(text) }
