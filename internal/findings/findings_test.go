package findings

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The identity is written by an agent, so two runs that spell the same finding
// with different case or spacing must land on one fingerprint.
func TestFingerprint_foldsCaseAndWhitespace(t *testing.T) {
	a, err := Fingerprint("internal/store/save.go::Store.Save::concurrency")
	require.NoError(t, err)
	b, err := Fingerprint("  Internal/Store/save.go::store.save::Concurrency \n")
	require.NoError(t, err)
	assert.Equal(t, a, b)
	assert.Len(t, a, 16)

	c, err := Fingerprint("internal/store/save.go::Store.Load::concurrency")
	require.NoError(t, err)
	assert.NotEqual(t, a, c, "a different symbol is a different finding")
}

func TestFingerprint_rejectsEmpty(t *testing.T) {
	_, err := Fingerprint(" \t ")
	require.Error(t, err)
}

func TestValidateScan(t *testing.T) {
	for _, ok := range []string{"findbugs", "deps", "security-scan", "a1"} {
		assert.NoError(t, ValidateScan(ok), ok)
	}
	for _, bad := range []string{"", "FindBugs", "find bugs", "-x", "1abc", "a/b"} {
		assert.Error(t, ValidateScan(bad), bad)
	}
}

func TestDecide(t *testing.T) {
	assert.Equal(t, File, Decide(PriorNone))
	assert.Equal(t, SkipOpen, Decide(PriorOpen))
	assert.Equal(t, FileRegression, Decide(PriorFixed))
	assert.Equal(t, SkipDeclined, Decide(PriorDeclined))
}

func TestDecideRecurring(t *testing.T) {
	assert.Equal(t, File, DecideRecurring(PriorNone))
	assert.Equal(t, SkipOpen, DecideRecurring(PriorOpen))
	assert.Equal(t, File, DecideRecurring(PriorFixed))
	assert.Equal(t, File, DecideRecurring(PriorDeclined))
}

func TestLedger_roundTripAndSupersede(t *testing.T) {
	ctx := context.Background()
	l, err := Open(filepath.Join(t.TempDir(), "sub", "findings.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })

	_, found, err := l.Lookup(ctx, "", "findbugs", "abc")
	require.NoError(t, err)
	assert.False(t, found)

	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	require.NoError(t, l.Put(ctx, Record{Scan: "findbugs", Fingerprint: "abc", Identity: "x::y::z", TicketKey: "SC-1", FiledAt: at}))
	rec, found, err := l.Lookup(ctx, "", "findbugs", "abc")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "SC-1", rec.TicketKey)
	assert.Equal(t, "x::y::z", rec.Identity)
	assert.Equal(t, at, rec.FiledAt)

	// A regression ticket replaces the fixed one it reopens.
	require.NoError(t, l.Put(ctx, Record{Scan: "findbugs", Fingerprint: "abc", Identity: "x::y::z", TicketKey: "SC-2"}))
	rec, _, err = l.Lookup(ctx, "", "findbugs", "abc")
	require.NoError(t, err)
	assert.Equal(t, "SC-2", rec.TicketKey)

	// Scan and project are part of the key.
	_, found, err = l.Lookup(ctx, "", "deps", "abc")
	require.NoError(t, err)
	assert.False(t, found)
	_, found, err = l.Lookup(ctx, "other", "findbugs", "abc")
	require.NoError(t, err)
	assert.False(t, found)
}

func TestLedger_putNeedsTicketKey(t *testing.T) {
	l, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	require.Error(t, l.Put(context.Background(), Record{Scan: "findbugs", Fingerprint: "abc"}))
}

func TestLedger_closedDatabaseErrors(t *testing.T) {
	l, err := Open(":memory:")
	require.NoError(t, err)
	require.NoError(t, l.Close())
	_, _, err = l.Lookup(context.Background(), "", "findbugs", "abc")
	require.Error(t, err)
	require.Error(t, l.Put(context.Background(), Record{Scan: "findbugs", Fingerprint: "abc", TicketKey: "SC-1"}))
}

func TestOpen_unwritableDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	l, err := Open(file)
	require.NoError(t, err)
	require.NoError(t, l.Close())
	_, err = Open(filepath.Join(file, "nested", "findings.db"))
	require.Error(t, err)
}

func TestDefaultDBPath(t *testing.T) {
	t.Setenv("HOME", "/home/x")
	assert.Equal(t, filepath.Join("/home/x", ".human", "findings.db"), DefaultDBPath())
}

func TestScanRuns_roundTrip(t *testing.T) {
	ctx := context.Background()
	l, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })

	_, ran, err := l.LastScanRun(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.False(t, ran)

	first := time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	require.NoError(t, l.RecordScanRun(ctx, "", "findbugs", first))
	require.NoError(t, l.RecordScanRun(ctx, "", "findbugs", first.Add(24*time.Hour)))
	at, ran, err := l.LastScanRun(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.True(t, ran)
	assert.Equal(t, first.Add(24*time.Hour), at)

	_, ran, err = l.LastScanRun(ctx, "other", "findbugs")
	require.NoError(t, err)
	assert.False(t, ran, "projects do not share runs")
}

func TestScanRuns_errors(t *testing.T) {
	ctx := context.Background()
	l, err := Open(":memory:")
	require.NoError(t, err)
	_, err = l.db.Exec(`INSERT INTO scan_runs (project, scan, started_at) VALUES ('', 'findbugs', 'garbage')`)
	require.NoError(t, err)
	_, _, err = l.LastScanRun(ctx, "", "findbugs")
	require.Error(t, err)

	require.NoError(t, l.Close())
	_, _, err = l.LastScanRun(ctx, "", "findbugs")
	require.Error(t, err)
	require.Error(t, l.RecordScanRun(ctx, "", "findbugs", time.Now()))
}

func TestScanBase_roundTrip(t *testing.T) {
	ctx := context.Background()
	l, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })

	base, err := l.LastScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.Equal(t, ScanBase{}, base, "a scan that never ran has no base")

	full := time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	require.NoError(t, l.RecordPendingScanBase(ctx, "", "findbugs", true, full))
	base, err = l.LastScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.Equal(t, ScanBase{}, base, "a launched run is no base until it finished")
	pending, ok, err := l.PendingScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, PendingBase{Full: true, At: full}, pending)

	require.NoError(t, l.SettleScanBase(ctx, "", "findbugs", true, "aaa"))
	base, err = l.LastScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.Equal(t, ScanBase{Commit: "aaa", FullAt: full}, base, "a finished full sweep is the base and the last full sweep")
	_, ok, err = l.PendingScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.False(t, ok, "nothing is pending once settled")

	require.NoError(t, l.RecordPendingScanBase(ctx, "", "findbugs", false, full.Add(24*time.Hour)))
	require.NoError(t, l.SettleScanBase(ctx, "", "findbugs", true, "bbb"))
	base, err = l.LastScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.Equal(t, ScanBase{Commit: "bbb", FullAt: full}, base, "a finished scoped run moves the commit and keeps the full sweep's time")

	require.NoError(t, l.RecordPendingScanBase(ctx, "", "findbugs", false, full.Add(48*time.Hour)))
	require.NoError(t, l.SettleScanBase(ctx, "", "findbugs", false, "ccc"))
	base, err = l.LastScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.Equal(t, ScanBase{Commit: "bbb", FullAt: full}, base, "a run that stopped leaves the base where it was")
	_, ok, err = l.PendingScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.False(t, ok)

	require.NoError(t, l.RecordPendingScanBase(ctx, "", "findbugs", true, full.Add(72*time.Hour)))
	require.NoError(t, l.SettleScanBase(ctx, "", "findbugs", false, "ddd"))
	base, err = l.LastScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.Equal(t, ScanBase{Commit: "bbb", FullAt: full}, base, "a full sweep that stopped is not the last full sweep")

	base, err = l.LastScanBase(ctx, "other", "findbugs")
	require.NoError(t, err)
	assert.Equal(t, ScanBase{}, base, "projects do not share bases")
	_, ok, err = l.PendingScanBase(ctx, "other", "findbugs")
	require.NoError(t, err)
	assert.False(t, ok)
	require.NoError(t, l.SettleScanBase(ctx, "other", "findbugs", true, "eee"), "settling with nothing pending changes nothing")
	base, err = l.LastScanBase(ctx, "other", "findbugs")
	require.NoError(t, err)
	assert.Equal(t, ScanBase{}, base)

	require.NoError(t, l.RecordPendingScanBase(ctx, "", "findbugs", false, full.Add(96*time.Hour)))
	require.NoError(t, l.SettleScanBase(ctx, "", "findbugs", true, ""))
	base, err = l.LastScanBase(ctx, "", "findbugs")
	require.NoError(t, err)
	assert.Equal(t, ScanBase{FullAt: full}, base, "a finished run whose commit is unknown leaves no commit, so the next run is full")
}

// A run record written before scoped runs existed opens, keeps its start time,
// and reads back with an empty base, which makes the next run a full sweep.
func TestOpen_migratesARunRecordWithoutBaseColumns(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "findings.db")
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE scan_runs (project TEXT NOT NULL DEFAULT '', scan TEXT NOT NULL, started_at TEXT NOT NULL, PRIMARY KEY (project, scan))`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO scan_runs VALUES ('', 'findbugs', '2026-12-01T03:00:00Z')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	for range 2 {
		l, err := Open(path)
		require.NoError(t, err)
		at, ran, err := l.LastScanRun(ctx, "", "findbugs")
		require.NoError(t, err)
		assert.True(t, ran)
		assert.Equal(t, time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC), at)
		base, err := l.LastScanBase(ctx, "", "findbugs")
		require.NoError(t, err)
		assert.Equal(t, ScanBase{}, base)
		_, pending, err := l.PendingScanBase(ctx, "", "findbugs")
		require.NoError(t, err)
		assert.False(t, pending)
		require.NoError(t, l.Close())
	}
}

func TestScanBase_errors(t *testing.T) {
	ctx := context.Background()
	l, err := Open(":memory:")
	require.NoError(t, err)
	_, err = l.db.Exec(`INSERT INTO scan_runs (project, scan, started_at, full_at) VALUES ('', 'findbugs', '2026-12-01T03:00:00Z', 'garbage')`)
	require.NoError(t, err)
	_, err = l.LastScanBase(ctx, "", "findbugs")
	require.Error(t, err)
	_, err = l.db.Exec(`UPDATE scan_runs SET pending_at = 'garbage'`)
	require.NoError(t, err)
	_, _, err = l.PendingScanBase(ctx, "", "findbugs")
	require.Error(t, err)

	require.NoError(t, l.Close())
	_, err = l.LastScanBase(ctx, "", "findbugs")
	require.Error(t, err)
	_, _, err = l.PendingScanBase(ctx, "", "findbugs")
	require.Error(t, err)
	require.Error(t, l.RecordPendingScanBase(ctx, "", "findbugs", true, time.Now()))
	require.Error(t, l.SettleScanBase(ctx, "", "findbugs", true, "aaa"))
}
