package findings

import (
	"context"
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
