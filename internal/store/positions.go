package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/aashish1502/clicode/internal/models"
)

// Positions returns where the user was in each buffer of a problem, by language.
func (d *DB) Positions(ctx context.Context, problemID int) (map[string]models.Position, error) {
	out := map[string]models.Position{}
	err := d.each(ctx, "SELECT language, line, col, scroll FROM positions WHERE problem_id = ?", problemID,
		func(rows *sql.Rows) error {
			var language string
			var p models.Position
			if err := rows.Scan(&language, &p.Line, &p.Col, &p.Scroll); err != nil {
				return err
			}
			out[language] = p
			return nil
		})
	if err != nil {
		return out, fmt.Errorf("reading positions for problem %d: %w", problemID, err)
	}
	return out, nil
}

// SavePositions records the positions given. Other languages keep theirs.
func (d *DB) SavePositions(ctx context.Context, problemID int, positions map[string]models.Position) error {
	err := d.tx(ctx, func(tx *sql.Tx) error {
		for language, p := range positions {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO positions (problem_id, language, line, col, scroll)
				VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (problem_id, language) DO UPDATE SET
					line = excluded.line, col = excluded.col, scroll = excluded.scroll`,
				problemID, language, p.Line, p.Col, p.Scroll); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("storing positions for problem %d: %w", problemID, err)
	}
	return nil
}
