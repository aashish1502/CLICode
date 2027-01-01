package catalog

import (
	"errors"
	"syscall"
)

const (
	processQueryLimitedInformation = 0x1000
	stillActive                    = 259 // the exit code of a process that has not exited
)

// running reports whether a process exists. Being refused permission also means
// there is something there.
func running(pid int) bool {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer syscall.CloseHandle(h)
	var code uint32
	// A process that has exited can still be opened while something refers to it.
	return syscall.GetExitCodeProcess(h, &code) == nil && code == stillActive
}
