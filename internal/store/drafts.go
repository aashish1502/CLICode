package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/aashish1502/clicode/internal/models"
)

// StartRun records that the app is running and returns the run's id.
func (d *DB) StartRun(ctx context.Context, pid int) (int64, error) {
	res, err := d.db.ExecContext(ctx,
		"INSERT INTO runs (pid, started_at) VALUES (?, ?)", pid, time.Now().Unix())
	if err != nil {
		return 0, fmt.Errorf("recording the start of this run: %w", err)
	}
	return res.LastInsertId()
}

// EndRun records a normal exit. A run that never gets here ended unexpectedly.
func (d *DB) EndRun(ctx context.Context, runID int64) error {
	if _, err := d.db.ExecContext(ctx, "DELETE FROM runs WHERE id = ?", runID); err != nil {
		return fmt.Errorf("recording the end of this run: %w", err)
	}
	return nil
}

// Drafts returns the unsaved work on a problem. Both maps are always usable.
func (d *DB) Drafts(ctx context.Context, problemID int) (models.Drafts, error) {
	out := models.Drafts{Code: map[string]string{}, Tests: map[int]models.TestCase{}}

	err := d.each(ctx, "SELECT language, code FROM drafts WHERE problem_id = ?", problemID,
		func(rows *sql.Rows) error {
			var language, code string
			if err := rows.Scan(&language, &code); err != nil {
				return err
			}
			out.Code[language] = code
			return nil
		})
	if err != nil {
		return out, fmt.Errorf("reading drafts for problem %d: %w", problemID, err)
	}

	err = d.each(ctx, "SELECT ord, input, expected_output FROM draft_tests WHERE problem_id = ?", problemID,
		func(rows *sql.Rows) error {
			var ord int
			var tc models.TestCase
			if err := rows.Scan(&ord, &tc.Input, &tc.ExpectedOutput); err != nil {
				return err
			}
			out.Tests[ord] = tc
			return nil
		})
	if err != nil {
		return out, fmt.Errorf("reading test drafts for problem %d: %w", problemID, err)
	}
	return out, nil
}

// SaveDrafts makes drafts the complete unsaved work on a problem. Anything
// stored before and missing from it is no longer unsaved, so it is deleted. It
// all happens in one transaction: a failure leaves the previous drafts in place.
func (d *DB) SaveDrafts(ctx context.Context, runID int64, problemID int, drafts models.Drafts) error {
	now := time.Now().Unix()
	err := d.tx(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"drafts", "draft_tests"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE problem_id = ?", problemID); err != nil {
				return err
			}
		}
		for language, code := range drafts.Code {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO drafts (problem_id, language, code, updated_at, run_id)
				VALUES (?, ?, ?, ?, ?)`,
				problemID, language, code, now, runID); err != nil {
				return err
			}
		}
		for ord, tc := range drafts.Tests {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO draft_tests (problem_id, ord, input, expected_output, updated_at, run_id)
				VALUES (?, ?, ?, ?, ?, ?)`,
				problemID, ord, tc.Input, tc.ExpectedOutput, now, runID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("storing drafts for problem %d: %w", problemID, err)
	}
	return nil
}

// Run is one launch of the app that has not recorded a normal exit.
type Run struct {
	ID  int64
	PID int
}

// Runs lists every such launch, including the one in progress.
func (d *DB) Runs(ctx context.Context) ([]Run, error) {
	rows, err := d.db.QueryContext(ctx, "SELECT id, pid FROM runs ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("reading runs: %w", err)
	}
	defer rows.Close()
	var runs []Run
	for rows.Next() {
		var r Run
		if err := rows.Scan(&r.ID, &r.PID); err != nil {
			return nil, fmt.Errorf("reading runs: %w", err)
		}
		runs = append(runs, r)
	}
	return runs, rows.Err()
}

// RunDrafts lists what one run last wrote. A problem's test edits count as one.
func (d *DB) RunDrafts(ctx context.Context, runID int64) ([]models.DraftInfo, error) {
	var out []models.DraftInfo
	err := d.each(ctx, `
		SELECT w.problem_id, COALESCE(p.title, ''), w.language, w.updated_at
		FROM (
			SELECT problem_id, language, updated_at, run_id FROM drafts
			UNION ALL
			SELECT problem_id, '', MAX(updated_at), run_id FROM draft_tests GROUP BY problem_id, run_id
		) w
		LEFT JOIN problems p ON p.id = w.problem_id
		WHERE w.run_id = ?
		ORDER BY w.problem_id, w.language`, runID,
		func(rows *sql.Rows) error {
			var info models.DraftInfo
			var at int64
			if err := rows.Scan(&info.ProblemID, &info.Title, &info.Language, &at); err != nil {
				return err
			}
			info.UpdatedAt = time.Unix(at, 0)
			out = append(out, info)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("listing drafts from an earlier run: %w", err)
	}
	return out, nil
}

// DiscardRun deletes what a run wrote, along with its record.
func (d *DB) DiscardRun(ctx context.Context, runID int64) error {
	err := d.tx(ctx, func(tx *sql.Tx) error {
		for _, query := range []string{
			"DELETE FROM drafts WHERE run_id = ?",
			"DELETE FROM draft_tests WHERE run_id = ?",
			"DELETE FROM runs WHERE id = ?",
		} {
			if _, err := tx.ExecContext(ctx, query, runID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("discarding drafts: %w", err)
	}
	return nil
}
