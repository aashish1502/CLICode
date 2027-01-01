//go:build !windows

package catalog

import (
	"errors"
	"os"
	"syscall"
)

// running reports whether a process exists. Signal 0 checks without disturbing
// it. Being refused permission also means there is something there.
func running(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, os.ErrPermission)
}
