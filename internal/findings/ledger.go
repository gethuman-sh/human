package findings

import (
	"context"
	"database/sql"
	stderrors "errors"
	"os"
	"path/filepath"
	"time"

	"github.com/gethuman-sh/human/errors"

	_ "modernc.org/sqlite" // pure-Go driver, same as the agent state store
)

// Record is one finding a scan filed, and the ticket that carries it.
type Record struct {
	Project     string
	Scan        string
	Fingerprint string
	Identity    string
	TicketKey   string
	// Area is the upkeep area the finding belongs to, see AreaOf.
	Area    string
	FiledAt time.Time
}

// Ledger remembers which ticket carries each finding.
type Ledger interface {
	Lookup(ctx context.Context, project, scan, fingerprint string) (Record, bool, error)
	Put(ctx context.Context, rec Record) error
}

// SQLiteLedger keeps the ledger in its own database rather than in the agent
// state store, because that store prunes old rows and a ledger that forgets a
// declined finding files it again.
type SQLiteLedger struct {
	db *sql.DB
}

// DefaultDBPath is ~/.human/findings.db, next to the daemon's other stores.
func DefaultDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".human", "findings.db")
	}
	return filepath.Join(home, ".human", "findings.db")
}

// Open opens (or creates) the ledger at dbPath. Use ":memory:" in tests.
func Open(dbPath string) (*SQLiteLedger, error) {
	if dbPath != ":memory:" {
		dir := filepath.Dir(dbPath)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, errors.WrapWithDetails(err, "create findings directory", "path", dir)
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, errors.WrapWithDetails(err, "open findings database", "path", dbPath)
	}
	db.SetMaxOpenConns(1)
	for _, stmt := range []string{
		"PRAGMA busy_timeout=5000",
		"PRAGMA journal_mode=WAL",
		`CREATE TABLE IF NOT EXISTS findings (
			project     TEXT NOT NULL DEFAULT '',
			scan        TEXT NOT NULL,
			fingerprint TEXT NOT NULL,
			identity    TEXT NOT NULL,
			ticket_key  TEXT NOT NULL,
			filed_at    TEXT NOT NULL,
			PRIMARY KEY (project, scan, fingerprint)
		)`,
		`CREATE TABLE IF NOT EXISTS scan_runs (
			project    TEXT NOT NULL DEFAULT '',
			scan       TEXT NOT NULL,
			started_at TEXT NOT NULL,
			PRIMARY KEY (project, scan)
		)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			_ = db.Close()
			return nil, errors.WrapWithDetails(err, "prepare findings database", "path", dbPath)
		}
	}
	if err := ensureUpkeep(db); err != nil {
		_ = db.Close()
		return nil, errors.WrapWithDetails(err, "migrate findings database", "path", dbPath)
	}
	if err := ensureScanRunColumns(db); err != nil {
		_ = db.Close()
		return nil, errors.WrapWithDetails(err, "migrate findings database", "path", dbPath)
	}
	return &SQLiteLedger{db: db}, nil
}

// Close releases the database.
func (l *SQLiteLedger) Close() error {
	return l.db.Close()
}

// Lookup returns the ticket recorded for a finding, if any.
func (l *SQLiteLedger) Lookup(ctx context.Context, project, scan, fingerprint string) (Record, bool, error) {
	row := l.db.QueryRowContext(ctx,
		`SELECT identity, ticket_key, area, filed_at FROM findings WHERE project = ? AND scan = ? AND fingerprint = ?`,
		project, scan, fingerprint)
	rec := Record{Project: project, Scan: scan, Fingerprint: fingerprint}
	var filedAt string
	err := row.Scan(&rec.Identity, &rec.TicketKey, &rec.Area, &filedAt)
	if stderrors.Is(err, sql.ErrNoRows) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, errors.WrapWithDetails(err, "look up finding", "scan", scan, "fingerprint", fingerprint)
	}
	rec.FiledAt, _ = time.Parse(time.RFC3339, filedAt)
	return rec, true, nil
}

// Put records the ticket that now carries a finding, replacing an earlier one:
// a regression ticket supersedes the fixed ticket it reopens.
func (l *SQLiteLedger) Put(ctx context.Context, rec Record) error {
	if rec.TicketKey == "" {
		return errors.WithDetails("finding record needs a ticket key", "scan", rec.Scan)
	}
	filedAt := rec.FiledAt
	if filedAt.IsZero() {
		filedAt = time.Now()
	}
	_, err := l.db.ExecContext(ctx,
		`INSERT INTO findings (project, scan, fingerprint, identity, ticket_key, filed_at, area)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (project, scan, fingerprint) DO UPDATE SET
		   identity = excluded.identity, ticket_key = excluded.ticket_key, filed_at = excluded.filed_at, area = excluded.area`,
		rec.Project, rec.Scan, rec.Fingerprint, rec.Identity, rec.TicketKey, filedAt.UTC().Format(time.RFC3339), rec.Area)
	if err != nil {
		return errors.WrapWithDetails(err, "record finding", "scan", rec.Scan, "ticket", rec.TicketKey)
	}
	return nil
}
