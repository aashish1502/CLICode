package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/aashish1502/clicode/internal/models"
)

// SyncPoint is where the last check for changes ended. Before the first one it
// is empty.
func (d *DB) SyncPoint(ctx context.Context) (epoch string, cursor int64, err error) {
	err = d.db.QueryRowContext(ctx, "SELECT epoch, cursor FROM sync").Scan(&epoch, &cursor)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return epoch, cursor, err
}

// ApplyIndex records what the server said about its problems, together with how
// far it got, so that an interrupted check continues from there. It touches
// neither downloaded text nor anything the user made.
func (d *DB) ApplyIndex(ctx context.Context, page models.IndexPage) error {
	err := d.tx(ctx, func(tx *sql.Tx) error {
		put, err := tx.PrepareContext(ctx, `
			INSERT INTO problems (id, title, platform, difficulty, url, epoch, version, withdrawn, has_content)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)
			ON CONFLICT(id) DO UPDATE SET
				title = excluded.title, platform = excluded.platform, difficulty = excluded.difficulty,
				url = excluded.url, epoch = excluded.epoch, version = excluded.version,
				withdrawn = excluded.withdrawn`)
		if err != nil {
			return err
		}
		defer put.Close()
		untag, err := tx.PrepareContext(ctx, "DELETE FROM problem_tags WHERE problem_id = ?")
		if err != nil {
			return err
		}
		defer untag.Close()
		tag, err := tx.PrepareContext(ctx, "INSERT INTO problem_tags (problem_id, ord, tag) VALUES (?, ?, ?)")
		if err != nil {
			return err
		}
		defer tag.Close()

		for _, p := range page.Problems {
			if p.ID <= 0 {
				continue
			}
			if _, err := put.ExecContext(ctx, p.ID, p.Title, p.Platform, p.Difficulty, p.URL,
				page.Epoch, p.Version, boolToInt(p.Withdrawn)); err != nil {
				return fmt.Errorf("problem %d: %w", p.ID, err)
			}
			if _, err := untag.ExecContext(ctx, p.ID); err != nil {
				return err
			}
			for i, t := range p.Tags {
				if _, err := tag.ExecContext(ctx, p.ID, i, t); err != nil {
					return err
				}
			}
		}

		if !page.More {
			// Everything has been listed by now, so what still belongs to another
			// database is not in this one.
			if _, err := tx.ExecContext(ctx,
				"UPDATE problems SET withdrawn = 1 WHERE epoch NOT IN ('', ?)", page.Epoch); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM sync"); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO sync (epoch, cursor) VALUES (?, ?)", page.Epoch, page.Cursor)
		return err
	})
	if err != nil {
		return fmt.Errorf("storing the problem index: %w", err)
	}
	return nil
}

// Copy says whether a problem's text is stored here, and is the latest.
func (d *DB) Copy(ctx context.Context, id int) (models.Copy, error) {
	var has, withdrawn, latest bool
	err := d.db.QueryRowContext(ctx, `
		SELECT has_content, withdrawn, epoch = content_epoch AND version = content_version
		FROM problems WHERE id = ?`, id).Scan(&has, &withdrawn, &latest)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return models.CopyMissing, fmt.Errorf("%w: %d", ErrNotFound, id)
	case err != nil:
		return models.CopyMissing, err
	case has && (latest || withdrawn): // there is nothing newer to get
		return models.CopyCurrent, nil
	case has:
		return models.CopyOutdated, nil
	case withdrawn:
		return models.CopyWithdrawn, nil
	}
	return models.CopyMissing, nil
}

// PutDownload stores a problem from the server.
func (d *DB) PutDownload(ctx context.Context, p *models.Download) error {
	return d.putProblem(ctx, &p.Problem, content{epoch: p.Epoch, version: p.Version, fetchedAt: time.Now().Unix()})
}

// DropOldContent removes the text of downloaded problems, except for the most
// recently opened ones and any with unsaved work. They stay listed, and the
// user's code stays too.
func (d *DB) DropOldContent(ctx context.Context, keep int) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT id FROM (
				SELECT p.id FROM problems p LEFT JOIN progress g ON g.problem_id = p.id
				WHERE p.has_content = 1 AND p.content_epoch != ''
				ORDER BY COALESCE(g.last_opened_at, 0) DESC, p.id LIMIT -1 OFFSET ?)
			WHERE id NOT IN (SELECT problem_id FROM drafts) AND id NOT IN (SELECT problem_id FROM draft_tests)`, keep)
		if err != nil {
			return err
		}
		defer rows.Close()
		var ids []int
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			for _, table := range contentTables {
				if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE problem_id = ?", id); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE problems SET description = '', has_content = 0, content_epoch = '', content_version = 0
				WHERE id = ?`, id); err != nil {
				return err
			}
		}
		return nil
	})
}
