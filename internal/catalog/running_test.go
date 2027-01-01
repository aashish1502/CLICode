package catalog

import (
	"os"
	"os/exec"
	"testing"
)

func TestRunning(t *testing.T) {
	if !running(os.Getpid()) {
		t.Error("this process is reported as gone")
	}
	// The test binary, asked to run no tests, exits at once.
	done := exec.Command(os.Args[0], "-test.run=^$")
	if err := done.Run(); err != nil {
		t.Fatal(err)
	}
	if running(done.Process.Pid) {
		t.Error("a finished process is reported as running")
	}
}
