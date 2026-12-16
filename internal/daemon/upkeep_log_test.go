package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gethuman-sh/human/internal/findings"
	"github.com/gethuman-sh/human/internal/marker"
	"github.com/gethuman-sh/human/internal/tracker"
)

type fakeUpkeepLog struct {
	records   []findings.Record
	entries   []findings.UpkeepEntry
	listErr   error
	appendErr error
}

func (f *fakeUpkeepLog) AppendUpkeep(_ context.Context, e findings.UpkeepEntry) error {
	if f.appendErr != nil {
		return f.appendErr
	}
	f.entries = append(f.entries, e)
	return nil
}

func (f *fakeUpkeepLog) UnclosedFindings(context.Context) ([]findings.Record, error) {
	return f.records, f.listErr
}

func (f *fakeUpkeepLog) events() []string {
	var out []string
	for _, e := range f.entries {
		out = append(out, e.TicketKey+" "+e.Event+" "+e.Detail)
	}
	return out
}

var upkeepT0 = time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)

func upkeepComment(minutes int, m marker.Marker) tracker.Comment {
	return tracker.Comment{Body: markerBody(m), Created: upkeepT0.Add(time.Duration(minutes) * time.Minute)}
}

// The life of one scan-filed ticket, as the markers on it record it.
func scanTicketThread() []tracker.Comment {
	return []tracker.Comment{
		upkeepComment(0, FindingMarker("findbugs", "abc", "SC-0")),
		{Body: "a person's comment", Created: upkeepT0.Add(time.Minute)},
		upkeepComment(10, marker.Marker{Type: MarkerImplementationFailed, Fields: fields("kind", "other")}),
		upkeepComment(20, marker.Marker{Type: markerReadyForReview, Fields: fields("branch", "fix/sc-1")}),
		upkeepComment(30, marker.Marker{Type: markerReviewComplete, Fields: fields("verdict", "fail")}),
		upkeepComment(40, marker.Marker{Type: markerReviewComplete, Fields: fields("verdict", "pass")}),
		upkeepComment(50, marker.Marker{Type: MarkerDeployFailed}),
		upkeepComment(60, marker.Marker{Type: MarkerDeployed, Fields: fields("pr", "https://pr/1")}),
	}
}

func TestUpkeepEvents_readsTheTicketsLifeFromItsMarkers(t *testing.T) {
	got := UpkeepEvents(scanTicketThread())
	var events []string
	for _, ev := range got {
		events = append(events, ev.Event+" "+ev.Detail)
	}
	assert.Equal(t, []string{
		"filed regression of SC-0", "fix-failed other", "fixed fix/sc-1", "review-failed fail",
		"review-passed pass", "deploy-failed ", "merged https://pr/1",
	}, events)
	assert.Equal(t, upkeepT0.Add(60*time.Minute), got[len(got)-1].At, "each event carries its marker's time")

	noFix := UpkeepEvents([]tracker.Comment{upkeepComment(0, marker.Marker{Type: markerNoFixNeeded, Fields: fields("verdict", "finding-gone")})})
	require.Len(t, noFix, 1)
	assert.Equal(t, UpkeepEvent{At: upkeepT0, Event: findings.EventNoFix, Detail: "finding-gone"}, noFix[0])
}

func upkeepDeps(log *fakeUpkeepLog) ReconcileDeps {
	return ReconcileDeps{UpkeepLog: log, UpkeepMemo: NewUpkeepMemo(), Logger: zerolog.Nop()}
}

func TestReconcileUpkeepLog_recordsAnOpenCardOnceUntilItChanges(t *testing.T) {
	log := &fakeUpkeepLog{records: []findings.Record{{Scan: "gardening", TicketKey: "SC-1", Identity: "x::y", Area: findings.AreaPerformance}}}
	deps := upkeepDeps(log)
	thread := scanTicketThread()[:3]
	cards := []ReconcileCard{{Key: "SC-1", Title: "Slow board", Comments: thread}, {Key: "SC-9"}}

	assert.Equal(t, 1, reconcileUpkeepLog(context.Background(), cards, deps, upkeepT0))
	assert.Equal(t, []string{"SC-1 filed regression of SC-0", "SC-1 fix-failed other"}, log.events())
	first := log.entries[0]
	assert.Equal(t, findings.UpkeepEntry{Project: "", At: upkeepT0, Area: findings.AreaPerformance, Scan: "gardening",
		Event: findings.EventFiled, TicketKey: "SC-1", Title: "Slow board", Identity: "x::y", Detail: "regression of SC-0"}, first)

	assert.Zero(t, reconcileUpkeepLog(context.Background(), cards, deps, upkeepT0), "an unchanged card costs nothing")
	assert.Len(t, log.entries, 2)

	cards[0].Comments = scanTicketThread()[:4]
	assert.Equal(t, 1, reconcileUpkeepLog(context.Background(), cards, deps, upkeepT0))
	assert.Contains(t, log.events(), "SC-1 fixed fix/sc-1")
}

// A ticket that left the board is read from the tracker once, recorded with
// its closing, and the reads per pass are bounded.
func TestReconcileUpkeepLog_readsTicketsOffTheBoard(t *testing.T) {
	log := &fakeUpkeepLog{}
	for _, key := range []string{"SC-1", "SC-2", "SC-3", "SC-4", "SC-5", "SC-6"} {
		log.records = append(log.records, findings.Record{Scan: "findbugs", TicketKey: key})
	}
	deps := upkeepDeps(log)
	var read []string
	deps.ReadTicket = func(_ context.Context, key string) (UpkeepTicket, error) {
		read = append(read, key)
		return UpkeepTicket{Closed: key == "SC-1", Title: "Lost update", Comments: scanTicketThread()[:1]}, nil
	}

	reconcileUpkeepLog(context.Background(), nil, deps, upkeepT0)
	assert.Equal(t, []string{"SC-1", "SC-2", "SC-3", "SC-4", "SC-5"}, read, "at most upkeepReadsPerPass reads a pass")
	assert.Contains(t, log.events(), "SC-1 closed ")
	assert.NotContains(t, log.events(), "SC-2 closed ")
	for _, e := range log.entries {
		assert.Equal(t, findings.AreaBugs, e.Area, "a record without an area takes its scan's")
		assert.Equal(t, "Lost update", e.Title, "an entry carries the ticket's title as the tracker reads it")
	}

	read = nil
	reconcileUpkeepLog(context.Background(), nil, deps, upkeepT0.Add(time.Minute))
	assert.Equal(t, []string{"SC-6"}, read, "a ticket read within the hour is not read again")

	read = nil
	reconcileUpkeepLog(context.Background(), nil, deps, upkeepT0.Add(upkeepReadInterval))
	assert.Len(t, read, 5)
}

func TestReconcileUpkeepLog_aCardOfAnotherProjectIsNotThisRecordsCard(t *testing.T) {
	log := &fakeUpkeepLog{records: []findings.Record{{Project: "alpha", Scan: "findbugs", TicketKey: "SC-1"}}}
	deps := upkeepDeps(log)
	deps.UpkeepProject = func(string) string { return "beta" }
	cards := []ReconcileCard{{Key: "SC-1", Comments: scanTicketThread()}}
	reconcileUpkeepLog(context.Background(), cards, deps, upkeepT0)
	assert.Empty(t, log.entries)
}

func TestReconcileUpkeepLog_failuresRecordNothingAndRetry(t *testing.T) {
	assert.Zero(t, reconcileUpkeepLog(context.Background(), nil, ReconcileDeps{}, upkeepT0), "no log disables the pass")

	listing := &fakeUpkeepLog{listErr: assert.AnError}
	assert.Zero(t, reconcileUpkeepLog(context.Background(), nil, upkeepDeps(listing), upkeepT0))

	failing := &fakeUpkeepLog{records: []findings.Record{{Scan: "findbugs", TicketKey: "SC-1"}}, appendErr: assert.AnError}
	deps := upkeepDeps(failing)
	cards := []ReconcileCard{{Key: "SC-1", Comments: scanTicketThread()[:1]}}
	assert.Zero(t, reconcileUpkeepLog(context.Background(), cards, deps, upkeepT0))
	failing.appendErr = nil
	assert.Equal(t, 1, reconcileUpkeepLog(context.Background(), cards, deps, upkeepT0), "a card whose write failed is read again")

	unreadable := &fakeUpkeepLog{records: []findings.Record{{Scan: "findbugs", TicketKey: "SC-1"}}}
	deps = upkeepDeps(unreadable)
	deps.ReadTicket = func(context.Context, string) (UpkeepTicket, error) { return UpkeepTicket{}, assert.AnError }
	assert.Zero(t, reconcileUpkeepLog(context.Background(), nil, deps, upkeepT0))
	assert.Empty(t, unreadable.entries)
}

func TestUpkeepViewOf(t *testing.T) {
	assert.Nil(t, UpkeepViewOf(nil, nil), "a project that never logged anything carries no section")
	e := func(key, event, detail string, minutes int) findings.UpkeepEntry {
		return findings.UpkeepEntry{At: upkeepT0.Add(time.Duration(minutes) * time.Minute), Area: findings.AreaBugs, Scan: "findbugs",
			Event: event, TicketKey: key, Title: "Title " + key, Identity: "id " + key, Detail: detail}
	}
	tickets := []findings.UpkeepEntry{
		e("SC-1", findings.EventFiled, "", 0), e("SC-1", findings.EventMerged, "https://pr/1", 10), e("SC-1", findings.EventClosed, "", 11),
		e("SC-2", findings.EventFiled, "", 0), e("SC-2", findings.EventClosed, "", 12),
	}
	recent := []findings.UpkeepEntry{tickets[4], tickets[2], tickets[1]}
	view := UpkeepViewOf(tickets, recent)
	require.NotNil(t, view)
	assert.Equal(t, []UpkeepAreaRecord{{Area: "bugs", Filed: 2, Merged: 1, Rejected: 1}}, view.Areas)
	require.Len(t, view.Log, 2, "the close after a merge says nothing the merge did not")
	assert.Equal(t, UpkeepLogEntry{At: "2026-12-16T03:12:00Z", Area: "bugs", Scan: "findbugs", Event: "closed",
		Text: "Closed without a fix", Key: "SC-2", Title: "Title SC-2", Identity: "id SC-2"}, view.Log[0])
	assert.Equal(t, "Fix merged", view.Log[1].Text)
	assert.Equal(t, "https://pr/1", view.Log[1].Detail)
}

// Every line reads as plain words: no branch names, hashes or verdict codes.
func TestUpkeepText(t *testing.T) {
	for _, c := range []struct{ scan, event, detail, want string }{
		{"findbugs", "run", "full sweep", "Bug scan: checked the whole codebase"},
		{"security", "run", "changes since 0123456789ab", "Security scan: checked the changes since its last run"},
		{"deps", "run", "full sweep", "Dependency check: checked the whole codebase"},
		{"gardening", "run", "full sweep", "Gardening scan: checked the whole codebase"},
		{"custom", "run", "full sweep", "custom scan: checked the whole codebase"},
		{"findbugs", "run-stopped", "", "Bug scan: stopped before finishing; the next run covers what it missed"},
		{"findbugs", "filed", "", "Filed"},
		{"findbugs", "filed", "regression of SC-3", "Filed again: it came back after the fix in SC-3"},
		{"gardening", "fixed", "refactor/sc-1", "Fix ready for review"},
		{"findbugs", "review-passed", "pass", "Passed review"},
		{"findbugs", "review-failed", "fail", "Failed review"},
		{"gardening", "fix-failed", "exhausted-fix-rounds", "Fix failed: ran out of attempts"},
		{"findbugs", "fix-failed", "other", "Fix failed"},
		{"findbugs", "no-fix", "not-a-bug", "No fix needed: not a bug"},
		{"gardening", "no-fix", "finding-gone", "No fix needed: the problem is already gone"},
		{"deps", "no-fix", "nothing-landed", "No fix needed: no upgrade could be applied"},
		{"findbugs", "no-fix", "some-new-verdict", "No fix needed"},
		{"findbugs", "merged", "https://pr/1", "Fix merged"},
		{"findbugs", "deploy-failed", "", "Merge failed"},
		{"findbugs", "closed", "", "Closed without a fix"},
		{"findbugs", "something-new", "", "something-new"},
	} {
		assert.Equal(t, c.want, UpkeepText(c.scan, c.event, c.detail), c.event+" "+c.detail)
	}
}

// Each kind a stage may stop with has words, except "other", which says
// nothing more than that the fix failed.
func TestUpkeepText_everyBlockerKindHasWords(t *testing.T) {
	for _, kind := range marker.BlockerKinds() {
		if kind == "other" {
			continue
		}
		assert.NotEmpty(t, fixFailures[kind], kind)
	}
}

func TestScanRunEntry(t *testing.T) {
	full := ScanRunEntry("p", "security", "", upkeepT0)
	assert.Equal(t, findings.UpkeepEntry{Project: "p", At: upkeepT0, Area: findings.AreaSecurity, Scan: "security", Event: findings.EventRun, Detail: "full sweep"}, full)
	scoped := ScanRunEntry("p", "findbugs", "0123456789abcdef0123456789abcdef01234567", upkeepT0)
	assert.Equal(t, "changes since 0123456789ab", scoped.Detail)
	assert.Equal(t, "changes since abc", ScanRunEntry("p", "findbugs", "abc", upkeepT0).Detail)
	assert.Empty(t, ScanRunEntry("p", "gardening", "", upkeepT0).Area, "a gardening run spans several areas")
}

func TestFileFinding_recordsTheFindingsArea(t *testing.T) {
	ctx := context.Background()
	_, l, deps := findingFixture(t)
	_, err := FileFinding(ctx, deps, findingReq)
	require.NoError(t, err)
	garden := FindingRequest{Title: "Slow board", Scan: "gardening", Finding: "board::n+1 call", Area: findings.AreaPerformance}
	_, err = FileFinding(ctx, deps, garden)
	require.NoError(t, err)

	open, err := l.UnclosedFindings(ctx)
	require.NoError(t, err)
	require.Len(t, open, 2)
	assert.Equal(t, findings.AreaBugs, open[0].Area)
	assert.Equal(t, findings.AreaPerformance, open[1].Area)
}
