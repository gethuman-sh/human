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
		"ALTER TABLE scan_runs ADD COLUMN pending_sha TEXT NOT NULL DEFAULT ''",
		"ALTER TABLE scan_runs ADD COLUMN pending_full INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE scan_runs ADD COLUMN pending_at TEXT NOT NULL DEFAULT ''",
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

// PendingBase is what a launched run leaves as the base once it is known to
// have finished: the commit it started on, whether it swept everything, and
// when it started.
type PendingBase struct {
	Commit string
	Full   bool
	At     time.Time
}

// RecordPendingScanBase records the commit a run starts on. It becomes the
// base only when the run is known to have finished: a run that stops part-way
// has not read the changes up to that commit, and a base moved past them would
// skip them until the next full sweep. A later launch replaces a pending base
// that was never settled, which leaves the previous base in place.
func (l *SQLiteLedger) RecordPendingScanBase(ctx context.Context, project, scan, commit string, full bool, at time.Time) error {
	stamp := at.UTC().Format(time.RFC3339)
	_, err := l.db.ExecContext(ctx,
		`INSERT INTO scan_runs (project, scan, started_at, pending_sha, pending_full, pending_at) VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (project, scan) DO UPDATE SET
		   pending_sha = excluded.pending_sha,
		   pending_full = excluded.pending_full,
		   pending_at = excluded.pending_at`,
		project, scan, stamp, commit, full, stamp)
	if err != nil {
		return errors.WrapWithDetails(err, "record pending scan base", "scan", scan)
	}
	return nil
}

// PendingScanBase returns the base of a launched run that is not settled yet,
// and false when there is none.
func (l *SQLiteLedger) PendingScanBase(ctx context.Context, project, scan string) (PendingBase, bool, error) {
	var commit, at string
	var full bool
	err := l.db.QueryRowContext(ctx,
		`SELECT pending_sha, pending_full, pending_at FROM scan_runs WHERE project = ? AND scan = ?`,
		project, scan).Scan(&commit, &full, &at)
	if stderrors.Is(err, sql.ErrNoRows) {
		return PendingBase{}, false, nil
	}
	if err != nil {
		return PendingBase{}, false, errors.WrapWithDetails(err, "read pending scan base", "scan", scan)
	}
	if at == "" {
		return PendingBase{}, false, nil
	}
	started, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return PendingBase{}, false, errors.WrapWithDetails(err, "parse pending scan base", "scan", scan, "value", at)
	}
	return PendingBase{Commit: commit, Full: full, At: started}, true, nil
}

// SettleScanBase ends a pending base. A run that finished makes it the base,
// and a finished full sweep is the last full sweep; a run that did not finish
// leaves the previous base, so the next scoped run reads the changes it
// missed. Nothing is pending afterwards either way.
func (l *SQLiteLedger) SettleScanBase(ctx context.Context, project, scan string, finished bool) error {
	stmt := `UPDATE scan_runs SET pending_sha = '', pending_full = 0, pending_at = ''
		 WHERE project = ? AND scan = ? AND pending_at != ''`
	if finished {
		stmt = `UPDATE scan_runs SET
		   commit_sha = pending_sha,
		   full_at = CASE WHEN pending_full = 1 THEN pending_at ELSE full_at END,
		   pending_sha = '', pending_full = 0, pending_at = ''
		 WHERE project = ? AND scan = ? AND pending_at != ''`
	}
	if _, err := l.db.ExecContext(ctx, stmt, project, scan); err != nil {
		return errors.WrapWithDetails(err, "settle scan base", "scan", scan)
	}
	return nil
}
