// Package catalog is the only data API the screens see.
//
// It decides where a problem comes from: the local SQLite store, and a server
// that fills it if one is set. Only Sync and Download use the network, so
// everything else answers at once.
//
// It also guarantees the app starts. If the database cannot be opened at all,
// Open falls back to a read-only catalog served straight from the embedded seed
// JSON: problems still list and still open, saving is the only thing lost. A
// broken database is never a reason to refuse to launch.
package catalog

import (
	"context"
	"log"
	"os"

	"github.com/aashish1502/clicode/data"
	"github.com/aashish1502/clicode/internal/api"
	"github.com/aashish1502/clicode/internal/loader"
	"github.com/aashish1502/clicode/internal/models"
	"github.com/aashish1502/clicode/internal/store"
)

// Catalog is the read/write surface the router calls.
type Catalog interface {
	List(ctx context.Context) ([]models.ProblemListItem, error)
	Problem(ctx context.Context, id int) (*models.Problem, error)

	// Copy says whether Problem has the text, and the latest version of it.
	Copy(ctx context.Context, id int) (models.Copy, error)

	// Online reports whether a server is set, not whether it answers.
	Online() bool

	// Sync finds out which problems were added, changed or withdrawn, and
	// Download gets the text of one. Both can take as long as ctx allows.
	Sync(ctx context.Context) (changed bool, err error)
	Download(ctx context.Context, id int) (*models.Problem, error)

	// Solutions returns every saved buffer for a problem, keyed by language.
	Solutions(ctx context.Context, problemID int) (map[string]string, error)
	SaveSolution(ctx context.Context, problemID int, language, code string) error

	// Drafts is the work on a problem not yet saved. SaveDrafts replaces all of
	// it, so passing none clears what was stored.
	Drafts(ctx context.Context, problemID int) (models.Drafts, error)
	SaveDrafts(ctx context.Context, problemID int, drafts models.Drafts) error

	// EndRun marks a normal exit. Skipping it is how a crash is recognised.
	EndRun(ctx context.Context) error

	// Interrupted lists unsaved work left by runs that ended unexpectedly, and
	// ResolveInterrupted keeps or discards it.
	Interrupted(ctx context.Context) ([]models.DraftInfo, error)
	ResolveInterrupted(ctx context.Context, keep bool) error

	// LastLanguage and LastOpened are what replaced session.json.
	LastLanguage(ctx context.Context, problemID int) (string, error)
	LastOpened(ctx context.Context) (int, error)
	MarkOpened(ctx context.Context, problemID int, language string) error

	// Positions is where the user was in each buffer of a problem, by language.
	// SavePositions leaves languages it is not given as they were.
	Positions(ctx context.Context, problemID int) (map[string]models.Position, error)
	SavePositions(ctx context.Context, problemID int, positions map[string]models.Position) error

	// Writable reports whether saving actually persists. False on the seed
	// fallback, so the UI can say so instead of silently dropping writes.
	Writable() bool

	Close() error
}

// Open returns the catalog the app should use. The server is an address, or
// empty to work without one.
//
// It never returns an error: a database that will not open degrades to the
// read-only seed rather than stopping the app. The reason is logged.
func Open(server string) Catalog {
	path, err := store.DefaultPath()
	if err != nil {
		log.Printf("catalog: no home directory (%v); running from the embedded seed, saves will not persist", err)
		return seedOnly{}
	}
	return openAt(path, server)
}

func openAt(path, server string) Catalog {
	db, err := store.Open(path)
	if err != nil {
		log.Printf("catalog: cannot open %s (%v); running from the embedded seed, saves will not persist", path, err)
		return seedOnly{}
	}
	if err := db.Seed(context.Background(), data.Problems()); err != nil {
		// Seeding failed but the database is open. Keep it: an empty catalog
		// is recoverable on the next launch, and any solutions already saved
		// are still reachable.
		log.Printf("catalog: seeding failed: %v", err)
	}
	runID, err := db.StartRun(context.Background(), os.Getpid())
	if err != nil {
		// Drafts still work; only noticing a crash of this run does not.
		log.Printf("catalog: %v", err)
	}
	return &local{db: db, runID: runID, server: connect(server)}
}

// local is the normal case: everything served from SQLite. See server.go for how
// it is kept up to date.
type local struct {
	db     *store.DB
	runID  int64
	server *api.Client // nil if none is set

	interrupted []int64 // runs found by Interrupted and not yet resolved
}

func (l *local) List(ctx context.Context) ([]models.ProblemListItem, error) {
	return l.db.List(ctx)
}

func (l *local) Solutions(ctx context.Context, problemID int) (map[string]string, error) {
	return l.db.Solutions(ctx, problemID)
}

func (l *local) SaveSolution(ctx context.Context, problemID int, language, code string) error {
	return l.db.SaveSolution(ctx, problemID, language, code)
}

func (l *local) Drafts(ctx context.Context, problemID int) (models.Drafts, error) {
	return l.db.Drafts(ctx, problemID)
}

func (l *local) SaveDrafts(ctx context.Context, problemID int, drafts models.Drafts) error {
	return l.db.SaveDrafts(ctx, l.runID, problemID, drafts)
}

func (l *local) EndRun(ctx context.Context) error { return l.db.EndRun(ctx, l.runID) }

func (l *local) LastLanguage(ctx context.Context, problemID int) (string, error) {
	return l.db.LastLanguage(ctx, problemID)
}

func (l *local) LastOpened(ctx context.Context) (int, error) {
	return l.db.LastOpened(ctx)
}

func (l *local) Positions(ctx context.Context, problemID int) (map[string]models.Position, error) {
	return l.db.Positions(ctx, problemID)
}

func (l *local) SavePositions(ctx context.Context, problemID int, positions map[string]models.Position) error {
	return l.db.SavePositions(ctx, problemID, positions)
}

func (l *local) MarkOpened(ctx context.Context, problemID int, language string) error {
	return l.db.MarkOpened(ctx, problemID, language)
}

func (l *local) Writable() bool { return true }

func (l *local) Close() error { return l.db.Close() }

// seedOnly serves the embedded JSON directly, with no persistence.
//
// This is the degraded path -- read-only disk, no home directory, a corrupt
// database file. The app is fully usable for reading and solving; only saving
// is lost, and Writable() reports that so the UI can say so.
type seedOnly struct{}

func (seedOnly) List(context.Context) ([]models.ProblemListItem, error) {
	return loader.MakeProblemList()
}

func (seedOnly) Problem(_ context.Context, id int) (*models.Problem, error) {
	return loader.LoadProblem(id)
}

func (seedOnly) Solutions(context.Context, int) (map[string]string, error) {
	return map[string]string{}, nil
}

func (seedOnly) SaveSolution(context.Context, int, string, string) error {
	return ErrReadOnly
}

func (seedOnly) Drafts(context.Context, int) (models.Drafts, error) { return models.Drafts{}, nil }

func (seedOnly) SaveDrafts(context.Context, int, models.Drafts) error { return ErrReadOnly }

func (seedOnly) EndRun(context.Context) error { return nil }

func (seedOnly) LastLanguage(context.Context, int) (string, error) { return "", nil }

func (seedOnly) LastOpened(context.Context) (int, error) { return 0, nil }

func (seedOnly) MarkOpened(context.Context, int, string) error { return nil }

func (seedOnly) Positions(context.Context, int) (map[string]models.Position, error) {
	return nil, nil
}

func (seedOnly) SavePositions(context.Context, int, map[string]models.Position) error {
	return ErrReadOnly
}

func (seedOnly) Writable() bool { return false }

func (seedOnly) Close() error { return nil }
