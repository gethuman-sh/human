package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"

	"github.com/gethuman-sh/human/errors"
	"github.com/gethuman-sh/human/internal/tracker"
)

func scanFiled(key, scan string, filed time.Time, more ...string) ReconcileCard {
	card := ReconcileCard{Key: key}
	card.Comments = append(card.Comments, cmt(markerBody(FindingMarker(scan, "0123456789abcdef", "")), filed))
	for i, body := range more {
		card.Comments = append(card.Comments, cmt(body, filed.Add(time.Duration(i+1)*time.Minute)))
	}
	return card
}

type scanFixRecorder struct {
	started []string
	refuse  map[string]bool
	fail    map[string]bool
}

func (r *scanFixRecorder) start(_ context.Context, key string) (bool, error) {
	if r.fail[key] {
		return false, errors.WithDetails("launch failed", "key", key)
	}
	if r.refuse[key] {
		return false, nil
	}
	r.started = append(r.started, key)
	return true, nil
}

func scanFixDeps(r *scanFixRecorder, optedIn ...string) ReconcileDeps {
	return ReconcileDeps{
		StartScanFix: r.start,
		ScanAutoFix: func(_, scan string) bool {
			for _, s := range optedIn {
				if s == scan {
					return true
				}
			}
			return false
		},
		Logger: zerolog.Nop(),
	}
}

var scanBase = time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)

func TestReconcileScanFindings_startsOldestFirstUpToTheCap(t *testing.T) {
	cards := []ReconcileCard{
		scanFiled("SC-3", "findbugs", scanBase.Add(2*time.Minute)),
		scanFiled("SC-1", "findbugs", scanBase),
		scanFiled("SC-2", "security", scanBase.Add(time.Minute)),
	}
	r := &scanFixRecorder{}
	n := reconcileScanFindings(context.Background(), cards, DrivableCards{cards: cards}, scanFixDeps(r, "findbugs", "security"), scanBase)
	assert.Equal(t, 2, n)
	assert.Equal(t, []string{"SC-1", "SC-2"}, r.started)
}

func TestReconcileScanFindings_runningTicketsHoldTheirSlots(t *testing.T) {
	running := scanFiled("SC-9", "findbugs", scanBase, ImplementationStartedHeader)
	waiting := scanFiled("SC-1", "findbugs", scanBase)
	cards := []ReconcileCard{running, waiting}

	r := &scanFixRecorder{}
	assert.Equal(t, 1, reconcileScanFindings(context.Background(), cards, DrivableCards{cards: cards}, scanFixDeps(r, "findbugs"), scanBase))
	assert.Equal(t, []string{"SC-1"}, r.started)

	// Both slots taken: nothing starts, even though SC-1 waits. The running
	// cards count although the gate kept them out of the drivable set.
	full := []ReconcileCard{running, scanFiled("SC-8", "findbugs", scanBase, ImplementationStartedHeader), waiting}
	r = &scanFixRecorder{}
	assert.Zero(t, reconcileScanFindings(context.Background(), full, DrivableCards{cards: []ReconcileCard{waiting}}, scanFixDeps(r, "findbugs"), scanBase))
	assert.Empty(t, r.started)
}

// Only a scheduled scan opts its tickets in; a hand-filed bug is never started.
func TestReconcileScanFindings_onlyOptedInScanFindings(t *testing.T) {
	handFiled := ReconcileCard{Key: "SC-5"}
	cards := []ReconcileCard{scanFiled("SC-1", "security", scanBase), handFiled}
	r := &scanFixRecorder{}
	assert.Zero(t, reconcileScanFindings(context.Background(), cards, DrivableCards{cards: cards}, scanFixDeps(r, "findbugs"), scanBase))
	assert.Empty(t, r.started)
}

// A ticket a run already moved, stopped or failed is never restarted here.
func TestReconcileScanFindings_neverRestartsTouchedWork(t *testing.T) {
	cards := []ReconcileCard{
		scanFiled("SC-1", "findbugs", scanBase, ImplementationStartedHeader, ImplementationFailedHeader),
		scanFiled("SC-2", "findbugs", scanBase, TicketReviewStartedHeader),
	}
	r := &scanFixRecorder{}
	assert.Zero(t, reconcileScanFindings(context.Background(), cards, DrivableCards{cards: cards}, scanFixDeps(r, "findbugs"), scanBase))
	assert.Empty(t, r.started)
}

func TestReconcileScanFindings_aFailedOrRefusedStartFreesNoSlot(t *testing.T) {
	cards := []ReconcileCard{
		scanFiled("SC-1", "findbugs", scanBase),
		scanFiled("SC-2", "findbugs", scanBase.Add(time.Minute)),
		scanFiled("SC-3", "findbugs", scanBase.Add(2*time.Minute)),
		scanFiled("SC-4", "findbugs", scanBase.Add(3*time.Minute)),
	}
	r := &scanFixRecorder{fail: map[string]bool{"SC-1": true}, refuse: map[string]bool{"SC-2": true}}
	assert.Equal(t, 2, reconcileScanFindings(context.Background(), cards, DrivableCards{cards: cards}, scanFixDeps(r, "findbugs"), scanBase))
	assert.Equal(t, []string{"SC-3", "SC-4"}, r.started)
}

func TestReconcileScanFindings_disabledWithoutDeps(t *testing.T) {
	cards := []ReconcileCard{scanFiled("SC-1", "findbugs", scanBase)}
	assert.Zero(t, reconcileScanFindings(context.Background(), cards, DrivableCards{cards: cards}, ReconcileDeps{}, scanBase))
}

func TestReconcileOnce_startsScanFindings(t *testing.T) {
	cards := []ReconcileCard{scanFiled("SC-1", "findbugs", scanBase)}
	r := &scanFixRecorder{}
	deps := scanFixDeps(r, "findbugs")
	deps.ListCards = func(context.Context) ([]ReconcileCard, error) { return cards, nil }
	reconcileOnce(context.Background(), deps)
	assert.Equal(t, []string{"SC-1"}, r.started)
}

func reviewedScanCard(key, verdict string) ReconcileCard {
	return scanFiled(key, "findbugs", scanBase,
		"[human:ready-for-review]\nbranch: autofix/"+key,
		"[human:review-complete]\nverdict: "+verdict)
}

func TestReconcileScanDeploys_startsPassingReviewsOnly(t *testing.T) {
	cards := []ReconcileCard{
		reviewedScanCard("SC-1", "pass"),
		reviewedScanCard("SC-2", "fail"),
		reviewedScanCard("SC-3", "incomplete"),
		scanFiled("SC-4", "findbugs", scanBase),
	}
	r := &scanFixRecorder{}
	deps := scanFixDeps(r, "findbugs")
	deps.StartScanDeploy = r.start
	assert.Equal(t, 1, reconcileScanDeploys(context.Background(), DrivableCards{cards: cards}, deps, scanBase))
	assert.Equal(t, []string{"SC-1"}, r.started)
}

func TestReconcileScanDeploys_respectsOptInAndDeps(t *testing.T) {
	cards := []ReconcileCard{reviewedScanCard("SC-1", "pass")}
	r := &scanFixRecorder{}
	deps := scanFixDeps(r, "security")
	deps.StartScanDeploy = r.start
	assert.Zero(t, reconcileScanDeploys(context.Background(), DrivableCards{cards: cards}, deps, scanBase))
	assert.Zero(t, reconcileScanDeploys(context.Background(), DrivableCards{cards: cards}, scanFixDeps(r, "findbugs"), scanBase))

	r = &scanFixRecorder{fail: map[string]bool{"SC-1": true}}
	deps = scanFixDeps(r, "findbugs")
	deps.StartScanDeploy = r.start
	assert.Zero(t, reconcileScanDeploys(context.Background(), DrivableCards{cards: cards}, deps, scanBase))
}

// The deploy starts in the background and writes its first marker later; in
// that gap the card still reads as reviewed, and the next tick must not start a
// second deploy.
func TestReconcileScanDeploys_rememberedStartIsNotRepeated(t *testing.T) {
	cards := []ReconcileCard{reviewedScanCard("SC-1", "pass")}
	r := &scanFixRecorder{}
	deps := scanFixDeps(r, "findbugs")
	deps.StartScanDeploy = r.start
	deps.ScanStarts = NewScanStartMemory()

	assert.Equal(t, 1, reconcileScanDeploys(context.Background(), DrivableCards{cards: cards}, deps, scanBase))
	assert.Zero(t, reconcileScanDeploys(context.Background(), DrivableCards{cards: cards}, deps, scanBase.Add(2*time.Minute)))
	assert.Equal(t, 1, reconcileScanDeploys(context.Background(), DrivableCards{cards: cards}, deps, scanBase.Add(scanStartWindow)))
	assert.Equal(t, []string{"SC-1", "SC-1"}, r.started)
}

// A fix started a moment ago, not yet showing as running, still holds its slot.
func TestReconcileScanFindings_rememberedStartHoldsItsSlot(t *testing.T) {
	cards := []ReconcileCard{
		scanFiled("SC-1", "findbugs", scanBase),
		scanFiled("SC-2", "findbugs", scanBase.Add(time.Minute)),
		scanFiled("SC-3", "findbugs", scanBase.Add(2*time.Minute)),
	}
	r := &scanFixRecorder{}
	deps := scanFixDeps(r, "findbugs")
	deps.ScanStarts = NewScanStartMemory()
	assert.Equal(t, 2, reconcileScanFindings(context.Background(), cards, DrivableCards{cards: cards}, deps, scanBase))
	assert.Zero(t, reconcileScanFindings(context.Background(), cards, DrivableCards{cards: cards}, deps, scanBase.Add(2*time.Minute)))
	assert.Equal(t, []string{"SC-1", "SC-2"}, r.started)
}

func TestScanStartMemory_nilRemembersNothing(t *testing.T) {
	var m *ScanStartMemory
	m.mark("SC-1/fix", scanBase)
	assert.False(t, m.recent("SC-1/fix", scanBase))
}

// The board names the scan that filed a card, at every stage, and nothing for
// a card a person filed.
func TestDeriveBoardCard_carriesFilingScan(t *testing.T) {
	waiting := scanFiled("SC-1", "deps", scanBase)
	assert.Equal(t, "deps", DeriveBoardCard(waiting.Comments, tracker.CategoryUnstarted, false).Scan)

	running := scanFiled("SC-2", "gardening", scanBase, "[human:implementation-started]")
	derived := DeriveBoardCard(running.Comments, tracker.CategoryUnstarted, false)
	assert.Equal(t, BoardImplementation, derived.Stage)
	assert.Equal(t, "gardening", derived.Scan)

	assert.Empty(t, DeriveBoardCard(nil, tracker.CategoryUnstarted, false).Scan)
}
