package findings

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAreaOf(t *testing.T) {
	assert.Equal(t, AreaBugs, AreaOf("findbugs", ""))
	assert.Equal(t, AreaSecurity, AreaOf("security", "performance"), "a scan with one area keeps it")
	assert.Equal(t, AreaDependencies, AreaOf("deps", ""))
	assert.Equal(t, AreaDependencies, AreaOf("deps-refused", ""))
	assert.Equal(t, AreaPerformance, AreaOf("gardening", "performance"))
	assert.Empty(t, AreaOf("gardening", ""), "gardening without an area says nothing")
	assert.Empty(t, AreaOf("gardening", "bugs"))
	assert.Empty(t, AreaOf("brainstorm", ""))
}

func TestValidateArea(t *testing.T) {
	require.NoError(t, ValidateArea("gardening", "maintainability"))
	require.Error(t, ValidateArea("gardening", ""), "gardening must say which lens found it")
	require.Error(t, ValidateArea("gardening", "bugs"))
	require.NoError(t, ValidateArea("findbugs", ""))
	require.NoError(t, ValidateArea("findbugs", "bugs"))
	require.Error(t, ValidateArea("findbugs", "architecture"))
	require.NoError(t, ValidateArea("anything-else", ""))
}

func openMemory(t *testing.T) *SQLiteLedger {
	t.Helper()
	l, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func TestUpkeep_appendIsIdempotentAndRecentIsNewestFirst(t *testing.T) {
	ctx := context.Background()
	l := openMemory(t)
	t0 := time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	filed := UpkeepEntry{At: t0, Area: AreaBugs, Scan: "findbugs", Event: EventFiled, TicketKey: "SC-1", Title: "Lost update"}
	require.NoError(t, l.AppendUpkeep(ctx, filed))
	require.NoError(t, l.AppendUpkeep(ctx, filed))
	require.NoError(t, l.AppendUpkeep(ctx, UpkeepEntry{At: t0.Add(time.Hour), Scan: "findbugs", Event: EventRun, Detail: "full sweep"}))
	require.NoError(t, l.AppendUpkeep(ctx, UpkeepEntry{Project: "other", At: t0, Scan: "findbugs", Event: EventRun}))

	recent, err := l.RecentUpkeep(ctx, "", 10)
	require.NoError(t, err)
	require.Len(t, recent, 2, "the same event of the same ticket at the same moment is kept once; projects do not mix")
	assert.Equal(t, EventRun, recent[0].Event)
	assert.Equal(t, filed, recent[1])

	tickets, err := l.TicketUpkeep(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, []UpkeepEntry{filed}, tickets, "run entries belong to no ticket")
}

func TestUnclosedFindings_dropsTicketsRecordedClosed(t *testing.T) {
	ctx := context.Background()
	l := openMemory(t)
	t0 := time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	require.NoError(t, l.Put(ctx, Record{Scan: "gardening", Fingerprint: "a", Identity: "x::y", TicketKey: "SC-1", Area: AreaPerformance, FiledAt: t0}))
	require.NoError(t, l.Put(ctx, Record{Scan: "findbugs", Fingerprint: "b", TicketKey: "SC-2", FiledAt: t0.Add(time.Minute)}))

	open, err := l.UnclosedFindings(ctx)
	require.NoError(t, err)
	require.Len(t, open, 2)
	assert.Equal(t, Record{Scan: "gardening", Fingerprint: "a", Identity: "x::y", TicketKey: "SC-1", Area: AreaPerformance, FiledAt: t0}, open[0])

	require.NoError(t, l.AppendUpkeep(ctx, UpkeepEntry{At: t0, Scan: "gardening", Event: EventClosed, TicketKey: "SC-1"}))
	open, err = l.UnclosedFindings(ctx)
	require.NoError(t, err)
	require.Len(t, open, 1)
	assert.Equal(t, "SC-2", open[0].TicketKey)

	rec, found, err := l.Lookup(ctx, "", "gardening", "a")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, AreaPerformance, rec.Area)
}

// Each ticket counts once, by its furthest outcome; a failed fix is counted
// whatever came after it, because it says how often the area's fixes hold.
func TestAreaRecords(t *testing.T) {
	at := time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	e := func(key, area, event, detail string) UpkeepEntry {
		return UpkeepEntry{At: at, Area: area, Event: event, TicketKey: key, Detail: detail}
	}
	records := AreaRecords([]UpkeepEntry{
		e("B-1", AreaBugs, EventFiled, ""), e("B-1", AreaBugs, EventFixFailed, "other"), e("B-1", AreaBugs, EventMerged, "pr"), e("B-1", AreaBugs, EventClosed, ""),
		e("B-2", AreaBugs, EventFiled, ""), e("B-2", AreaBugs, EventNoFix, "not-a-bug"), e("B-2", AreaBugs, EventClosed, ""),
		e("B-3", AreaBugs, EventFiled, ""),
		e("B-4", AreaBugs, EventFiled, ""), e("B-4", AreaBugs, EventClosed, ""),
		e("A-1", AreaArchitecture, EventFiled, ""), e("A-1", AreaArchitecture, EventNoFix, "finding-gone"), e("A-1", AreaArchitecture, EventClosed, ""),
		e("D-1", AreaDependencies, EventFixed, "deps/d-1"),
		e("X-1", "", EventFiled, ""),
	})
	assert.Equal(t, []AreaRecord{
		{Area: AreaArchitecture, Filed: 1, NotNeeded: 1},
		{Area: AreaBugs, Filed: 4, Merged: 1, Rejected: 2, FixFailed: 1, Open: 1},
	}, records, "a ticket with no filed entry, or no area, is left out; areas keep their board order")
}

// A findings table written before areas existed opens and reads back with no
// area, and the upkeep log is created beside it.
func TestOpen_addsAreaToAnOlderFindingsTable(t *testing.T) {
	ctx := context.Background()
	l := openMemory(t)
	_, err := l.db.Exec(`DROP TABLE findings`)
	require.NoError(t, err)
	_, err = l.db.Exec(`CREATE TABLE findings (project TEXT NOT NULL DEFAULT '', scan TEXT NOT NULL, fingerprint TEXT NOT NULL,
		identity TEXT NOT NULL, ticket_key TEXT NOT NULL, filed_at TEXT NOT NULL, PRIMARY KEY (project, scan, fingerprint))`)
	require.NoError(t, err)
	_, err = l.db.Exec(`INSERT INTO findings VALUES ('', 'findbugs', 'a', 'x', 'SC-1', '2026-12-01T03:00:00Z')`)
	require.NoError(t, err)
	require.NoError(t, ensureUpkeep(l.db))
	require.NoError(t, ensureUpkeep(l.db), "the second open finds the column already there")
	rec, found, err := l.Lookup(ctx, "", "findbugs", "a")
	require.NoError(t, err)
	require.True(t, found)
	assert.Empty(t, rec.Area)
}

func TestUpkeep_errorsOnAClosedStore(t *testing.T) {
	ctx := context.Background()
	l, err := Open(":memory:")
	require.NoError(t, err)
	require.NoError(t, l.Close())
	require.Error(t, l.AppendUpkeep(ctx, UpkeepEntry{Scan: "findbugs", Event: EventRun}))
	_, err = l.RecentUpkeep(ctx, "", 1)
	require.Error(t, err)
	_, err = l.TicketUpkeep(ctx, "")
	require.Error(t, err)
	_, err = l.UnclosedFindings(ctx)
	require.Error(t, err)
}
