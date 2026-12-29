package catalog

import (
	"context"
	"errors"
	"log"
	"os"
	"syscall"

	"github.com/aashish1502/clicode/internal/models"
)

// Interrupted finds runs that never recorded a normal exit and whose process is
// gone, and lists the drafts they left. Runs that left none are forgotten.
func (l *local) Interrupted(ctx context.Context) ([]models.DraftInfo, error) {
	runs, err := l.db.Runs(ctx)
	if err != nil {
		return nil, err
	}
	l.interrupted = nil
	var all []models.DraftInfo
	for _, run := range runs {
		if run.ID == l.runID || running(run.PID) {
			continue // this window, or another one that is still open
		}
		drafts, err := l.db.RunDrafts(ctx, run.ID)
		if err != nil {
			return nil, err
		}
		if len(drafts) == 0 {
			if err := l.db.EndRun(ctx, run.ID); err != nil {
				log.Printf("catalog: %v", err)
			}
			continue
		}
		l.interrupted = append(l.interrupted, run.ID)
		all = append(all, drafts...)
	}
	return all, nil
}

// ResolveInterrupted acts on what Interrupted found. Keeping the drafts only
// takes forgetting the run: they are restored when their problem is opened, like
// any other draft.
func (l *local) ResolveInterrupted(ctx context.Context, keep bool) error {
	resolve := l.db.DiscardRun
	if keep {
		resolve = l.db.EndRun
	}
	for _, id := range l.interrupted {
		if err := resolve(ctx, id); err != nil {
			return err
		}
	}
	l.interrupted = nil
	return nil
}

func (seedOnly) Interrupted(context.Context) ([]models.DraftInfo, error) { return nil, nil }

func (seedOnly) ResolveInterrupted(context.Context, bool) error { return nil }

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
