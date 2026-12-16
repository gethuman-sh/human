package findings

import (
	"context"
	"database/sql"
	stderrors "errors"
	"time"

	"github.com/gethuman-sh/human/errors"
)

// LastScanRun returns when a scan was last started for a project. The time is
// kept beside the ledger rather than in the agent state store because that
// store prunes after two weeks, and a weekly scan whose last run was pruned
// would look as if it had never run.
func (l *SQLiteLedger) LastScanRun(ctx context.Context, project, scan string) (time.Time, bool, error) {
	var startedAt string
	err := l.db.QueryRowContext(ctx,
		`SELECT started_at FROM scan_runs WHERE project = ? AND scan = ?`, project, scan).Scan(&startedAt)
	if stderrors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, errors.WrapWithDetails(err, "read last scan run", "scan", scan)
	}
	at, err := time.Parse(time.RFC3339, startedAt)
	if err != nil {
		return time.Time{}, false, errors.WrapWithDetails(err, "parse last scan run", "scan", scan, "value", startedAt)
	}
	return at, true, nil
}

// RecordScanRun records that a scan was started for a project.
func (l *SQLiteLedger) RecordScanRun(ctx context.Context, project, scan string, at time.Time) error {
	_, err := l.db.ExecContext(ctx,
		`INSERT INTO scan_runs (project, scan, started_at) VALUES (?, ?, ?)
		 ON CONFLICT (project, scan) DO UPDATE SET started_at = excluded.started_at`,
		project, scan, at.UTC().Format(time.RFC3339))
	if err != nil {
		return errors.WrapWithDetails(err, "record scan run", "scan", scan)
	}
	return nil
}
