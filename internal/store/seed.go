package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"

	"github.com/aashish1502/clicode/internal/models"
)

// Seed brings the built-in problems up to date from a filesystem of seed JSON --
// normally data.Problems(), the copy embedded in the binary.
//
// It does nothing while the files are the ones it last read, so it only works
// on the first launch, and on the first one after an update changed them. A
// problem that came from the server is never replaced, and nor is anything the
// user made.
func (d *DB) Seed(ctx context.Context, seed fs.FS) error {
	latest, err := fingerprint(seed)
	if err != nil {
		return fmt.Errorf("reading the built-in problems: %w", err)
	}
	var have string
	err = d.db.QueryRowContext(ctx, "SELECT fingerprint FROM built_in").Scan(&have)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("checking which built-in problems are stored: %w", err)
	}
	if have == latest {
		return nil
	}
	if err := d.reseed(ctx, seed); err != nil {
		return err
	}
	// Last, so that an update cut short is started again.
	return d.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM built_in"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO built_in (fingerprint) VALUES (?)", latest)
		return err
	})
}

// fingerprint changes whenever any seed file does.
func fingerprint(seed fs.FS) (string, error) {
	files, err := fs.Glob(seed, "*.json") // sorted
	if err != nil {
		return "", err
	}
	all := sha256.New()
	for _, name := range files {
		raw, err := fs.ReadFile(seed, name)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(all, "%s %x\n", name, sha256.Sum256(raw))
	}
	return hex.EncodeToString(all.Sum(nil)), nil
}

// reseed writes the seed set over whatever built-in problems are stored.
func (d *DB) reseed(ctx context.Context, seed fs.FS) error {
	raw, err := fs.ReadFile(seed, "problems_list.json")
	if err != nil {
		return fmt.Errorf("reading seed problem list: %w", err)
	}
	var items []models.ProblemListItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return fmt.Errorf("parsing seed problem list: %w", err)
	}

	for _, item := range items {
		listed, err := d.listed(ctx, item.Id)
		if err != nil {
			return err
		}
		if listed {
			continue
		}

		// The list row is written first so a problem exists before its detail
		// rows reference it, and so url survives -- only the list carries it.
		if err := d.PutListItem(ctx, item); err != nil {
			return err
		}
		p, err := readSeedProblem(seed, item.Id)
		if err != nil {
			// One malformed or missing seed file should not stop the app from
			// starting. The problem still lists (the list row was written
			// above); opening it is what will fail, and the log says why.
			log.Printf("seed: skipping problem %d: %v", item.Id, err)
			continue
		}
		if err := d.PutProblem(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// listed reports whether the server has told us about a problem. Then it, and not
// the copy in the app, has the last word.
func (d *DB) listed(ctx context.Context, id int) (bool, error) {
	var epoch string
	err := d.db.QueryRowContext(ctx, "SELECT epoch FROM problems WHERE id = ?", id).Scan(&epoch)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return epoch != "", err
}

// readSeedProblem parses one <id>.json from the seed set.
//
// Unlike loader.LoadProblem this does not reject an incomplete problem. Seed
// data that is missing a field should still be stored and shown as best it
// can be -- rejecting it here would make a problem vanish from a catalog its
// own index file says exists.
func readSeedProblem(seed fs.FS, id int) (*models.Problem, error) {
	name := fmt.Sprintf("%d.json", id)
	raw, err := fs.ReadFile(seed, name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("no seed file %s", name)
		}
		return nil, err
	}
	var p models.Problem
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", name, err)
	}
	// A seed file with no id of its own still belongs to the id that indexed it.
	if p.ID == 0 {
		p.ID = id
	}
	return &p, nil
}
