package screens

import (
	"context"
	"log"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aashish1502/clicode/internal/models"
)

// This file is the router's half of working with a server. Anything that waits
// for the network runs in a command, so the app never does.

const (
	// syncEvery is how old the problem list may get before opening it asks the
	// server for changes.
	syncEvery = 15 * time.Minute

	syncTimeout     = 2 * time.Minute // the first check can have a lot to fetch
	downloadTimeout = 15 * time.Second
	// With an older copy to show instead, waiting is worth less.
	updateTimeout = 3 * time.Second
)

// SyncMsg asks the router to check the server for changed problems. Manual is
// for when the user asked, who then gets an answer either way.
type SyncMsg struct{ Manual bool }

// syncStateMsg tells the problem list what to say about the server.
type syncStateMsg struct {
	Syncing bool
	Note    string
}

type syncedMsg struct {
	Changed bool
	Err     error
}

// listChangedMsg brings the problem list up to date.
type listChangedMsg struct{ Problems []models.ProblemListItem }

// ReloadProblemMsg asks to download a problem that is missing or out of date.
type ReloadProblemMsg struct{ ProblemID int }

type problemDownloadedMsg struct {
	ProblemID int
	Problem   *models.Problem
	Err       error
}

// problemOutdatedMsg tells an open problem that the server has a newer one. It
// stays as it is until the user asks.
type problemOutdatedMsg struct{}

func (r *Router) startSync(manual bool) tea.Cmd {
	if !r.data.Online() {
		return nil
	}
	r.syncAnswer = r.syncAnswer || manual
	if r.syncing {
		return nil
	}
	r.syncing = true
	r.stack.deliver(Key{ID: listScreenID}, syncStateMsg{Syncing: true})
	data := r.data
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
		defer cancel()
		changed, err := data.Sync(ctx)
		return syncedMsg{Changed: changed, Err: err}
	}
}

func (r *Router) synced(m syncedMsg) {
	note := "UP TO DATE"
	if m.Err != nil {
		log.Printf("checking for changed problems: %v", m.Err)
		note = "SERVER NOT REACHED"
	} else {
		r.syncedAt = time.Now()
	}
	if !r.syncAnswer {
		note = "" // nobody asked, so a failure is not worth a mention
	}
	r.syncing, r.syncAnswer = false, false
	list := Key{ID: listScreenID}
	r.stack.deliver(list, syncStateMsg{Note: note})

	// Also after an error: some of it may have arrived before that.
	if !m.Changed {
		return
	}
	items, err := r.data.List(context.Background())
	if err != nil {
		log.Printf("could not list the changed problems: %v", err)
		return
	}
	r.stack.deliver(list, listChangedMsg{Problems: items})
	for _, p := range r.stack.problems() {
		if r.copyOf(p.problem.ID) == models.CopyOutdated {
			r.stack.deliver(problemKey(p.problem.ID), problemOutdatedMsg{})
		}
	}
}

// copyOf is what this computer has of a problem. Without a server there is never
// anything newer.
func (r *Router) copyOf(id int) models.Copy {
	have, err := r.data.Copy(context.Background(), id)
	if err != nil {
		log.Printf("could not check the copy of problem %d: %v", id, err)
		return models.CopyCurrent
	}
	if have == models.CopyOutdated && !r.data.Online() {
		return models.CopyCurrent
	}
	return have
}

// forgetOutdated drops a problem's screen if the server has something better, so
// that opening it starts afresh. The user's work is in the database by then; if
// storing it failed, the screen stays.
func (r *Router) forgetOutdated(id int) {
	if !r.data.Online() {
		return
	}
	for _, p := range r.stack.problems() {
		if p.problem.ID != id {
			continue
		}
		have := r.copyOf(id)
		// A screen can still have text that was since dropped to save space.
		if have == models.CopyMissing && p.have != models.CopyMissing {
			continue
		}
		if (have != models.CopyCurrent || p.have != models.CopyCurrent) && p.drafts().Equal(r.stored[id].drafts) {
			r.stack.drop(problemKey(id))
		}
	}
}

// download fetches a problem for the screen that is waiting for it.
func (r *Router) download(id int, have models.Copy) tea.Cmd {
	timeout := downloadTimeout
	if have == models.CopyOutdated {
		timeout = updateTimeout
	}
	data := r.data
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		p, err := data.Download(ctx, id)
		if err != nil {
			log.Printf("downloading problem %d: %v", id, err)
		}
		return problemDownloadedMsg{ProblemID: id, Problem: p, Err: err}
	}
}
