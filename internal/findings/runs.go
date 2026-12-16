package findings

import (
	"context"
	"database/sql"
	stderrors "errors"
	"strings"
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

// ScanBase is what a scoped run is measured from: the commit the last run
// started on, and when the last full sweep started.
type ScanBase struct {
	Commit string
	FullAt time.Time
}

// ensureUpkeep creates the upkeep log and gives a findings table written
// before it the area column. The duplicate-column error is the expected answer
// on every open after the first.
func ensureUpkeep(db *sql.DB) error {
	for _, stmt := range []string{upkeepSchema, upkeepIndex} {
		if _, err := db.Exec(stmt); err != nil {
			return errors.WrapWithDetails(err, "create upkeep log")
		}
	}
	for _, stmt := range []string{
		"ALTER TABLE findings ADD COLUMN area TEXT NOT NULL DEFAULT ''",
		"ALTER TABLE upkeep_log ADD COLUMN title TEXT NOT NULL DEFAULT ''",
	} {
		if _, err := db.Exec(stmt); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return errors.WrapWithDetails(err, "add column", "stmt", stmt)
		}
	}
	return nil
}

// ensureScanRunColumns adds the scoped-run columns to a run record written
// before they existed. The duplicate-column error is the expected answer on
// every open after the first.
func ensureScanRunColumns(db *sql.DB) error {
	for _, stmt := range []string{
		"ALTER TABLE scan_runs ADD COLUMN commit_sha TEXT NOT NULL DEFAULT ''",
		"ALTER TABLE scan_runs ADD COLUMN full_at TEXT NOT NULL DEFAULT ''",
	} {
		if _, err := db.Exec(stmt); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return errors.WrapWithDetails(err, "add scan run column", "stmt", stmt)
		}
	}
	return nil
}

// LastScanBase returns the commit the last run of a scan started on and when
// its last full sweep started. A scan that never ran, or ran before either was
// recorded, has an empty base, which reads as "sweep everything".
func (l *SQLiteLedger) LastScanBase(ctx context.Context, project, scan string) (ScanBase, error) {
	var commit, fullAt string
	err := l.db.QueryRowContext(ctx,
		`SELECT commit_sha, full_at FROM scan_runs WHERE project = ? AND scan = ?`, project, scan).Scan(&commit, &fullAt)
	if stderrors.Is(err, sql.ErrNoRows) {
		return ScanBase{}, nil
	}
	if err != nil {
		return ScanBase{}, errors.WrapWithDetails(err, "read scan base", "scan", scan)
	}
	base := ScanBase{Commit: commit}
	if fullAt != "" {
		if base.FullAt, err = time.Parse(time.RFC3339, fullAt); err != nil {
			return ScanBase{}, errors.WrapWithDetails(err, "parse last full sweep", "scan", scan, "value", fullAt)
		}
	}
	return base, nil
}

// RecordScanBase records the commit a run started on and, for a full sweep,
// that the sweep started at. A scoped run keeps the last full sweep's time, so
// the next full sweep stays due on its own schedule.
func (l *SQLiteLedger) RecordScanBase(ctx context.Context, project, scan, commit string, full bool, at time.Time) error {
	stamp := at.UTC().Format(time.RFC3339)
	fullAt := ""
	if full {
		fullAt = stamp
	}
	_, err := l.db.ExecContext(ctx,
		`INSERT INTO scan_runs (project, scan, started_at, commit_sha, full_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (project, scan) DO UPDATE SET
		   commit_sha = excluded.commit_sha,
		   full_at = CASE WHEN excluded.full_at != '' THEN excluded.full_at ELSE scan_runs.full_at END`,
		project, scan, stamp, commit, fullAt)
	if err != nil {
		return errors.WrapWithDetails(err, "record scan base", "scan", scan)
	}
	return nil
}
