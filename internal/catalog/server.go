package catalog

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/aashish1502/clicode/internal/api"
	"github.com/aashish1502/clicode/internal/loader"
	"github.com/aashish1502/clicode/internal/models"
)

// keepProblems is how many downloaded problems stay on this computer. Ones with
// unsaved work are kept on top of that.
const keepProblems = 5

var errNoServer = errors.New("no server is set")

// connect is nil when no server is set, or its address makes no sense.
func connect(address string) *api.Client {
	if address == "" {
		return nil
	}
	c, err := api.New(address)
	if err != nil {
		log.Printf("catalog: working offline, apiUrl is not usable: %v", err)
		return nil
	}
	return c
}

func (l *local) Online() bool { return l.server != nil }

func (l *local) Sync(ctx context.Context) (changed bool, err error) {
	if l.server == nil {
		return false, errNoServer
	}
	for {
		epoch, cursor, err := l.db.SyncPoint(ctx)
		if err != nil {
			return changed, err
		}
		page, err := l.server.Index(ctx, epoch, cursor)
		if err != nil {
			return changed, err
		}
		if page.Epoch == epoch && page.Cursor == cursor {
			if page.More {
				return changed, fmt.Errorf("%w: the index does not move on", api.ErrFailed)
			}
			return changed, nil
		}
		if err := l.db.ApplyIndex(ctx, page); err != nil {
			return changed, err
		}
		changed = true
		if !page.More {
			return changed, nil
		}
	}
}

// Problem falls back to the built-in text for a problem that has one.
func (l *local) Problem(ctx context.Context, id int) (*models.Problem, error) {
	p, err := l.db.Problem(ctx, id)
	if err != nil || p.Description != "" {
		return p, err
	}
	if builtIn, err := loader.LoadProblem(id); err == nil {
		builtIn.Submissions = p.Submissions
		return builtIn, nil
	}
	return p, nil
}

func (l *local) Copy(ctx context.Context, id int) (models.Copy, error) {
	have, err := l.db.Copy(ctx, id)
	if err == nil && (have == models.CopyMissing || have == models.CopyWithdrawn) {
		if _, err := loader.LoadProblem(id); err == nil {
			if have == models.CopyWithdrawn {
				return models.CopyCurrent, nil
			}
			return models.CopyOutdated, nil
		}
	}
	return have, err
}

func (l *local) Download(ctx context.Context, id int) (*models.Problem, error) {
	if l.server == nil {
		return nil, errNoServer
	}
	d, err := l.server.Problem(ctx, id)
	if err != nil {
		return nil, err
	}
	// The request may have used up its time, and storing has to finish.
	ctx = context.WithoutCancel(ctx)
	if err := l.db.PutDownload(ctx, d); err != nil {
		log.Printf("catalog: problem %d will have to be downloaded again: %v", id, err)
		return &d.Problem, nil
	}
	if err := l.db.DropOldContent(ctx, keepProblems); err != nil {
		log.Printf("catalog: could not drop older problems: %v", err)
	}
	return l.db.Problem(ctx, id)
}

func (seedOnly) Online() bool { return false }

func (seedOnly) Sync(context.Context) (bool, error) { return false, errNoServer }

func (seedOnly) Copy(context.Context, int) (models.Copy, error) { return models.CopyCurrent, nil }

func (seedOnly) Download(context.Context, int) (*models.Problem, error) { return nil, errNoServer }
