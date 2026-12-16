package daemon

import (
	"context"
	"sort"
	"time"

	"github.com/gethuman-sh/human/internal/marker"
	"github.com/gethuman-sh/human/internal/tracker"
)

// ScanFixConcurrency caps how many scan-filed tickets run at once. A scan can
// file twenty tickets in one go; starting all of them would put twenty agent
// containers on one machine and twenty pull requests in front of one CI.
const ScanFixConcurrency = 2

// ScanFixStarter starts a scan-filed ticket through the board's own forward
// transition, the one a drop on Planning takes, so the ticket kind picks the
// fix pipeline and every guard of a hand-started run applies unchanged.
type ScanFixStarter func(ctx context.Context, pmKey string) (launched bool, err error)

// ScanAutoFixPolicy reports whether tickets the named scan files are fixed
// without a person. Scheduling a scan in .humanconfig is the opt-in: a scan
// started by hand from the board, with no schedule, leaves its tickets for a
// person to pick up as before.
type ScanAutoFixPolicy func(pmKey, scan string) bool

// reconcileScanFindings starts the fix of waiting scan-filed tickets, oldest
// first, until ScanFixConcurrency scan-filed tickets are running. The running
// count is taken over every open card, not only the drivable ones, because the
// cap is about what this pipeline has in flight, wherever it runs.
func reconcileScanFindings(ctx context.Context, all []ReconcileCard, drivable DrivableCards, deps ReconcileDeps) int {
	if deps.StartScanFix == nil || deps.ScanAutoFix == nil {
		return 0
	}
	running := runningScanFindings(all)
	if running >= ScanFixConcurrency {
		return 0
	}
	launched := 0
	for _, w := range waitingScanFindings(drivable.cards, deps.ScanAutoFix) {
		if running >= ScanFixConcurrency {
			break
		}
		ok, err := deps.StartScanFix(ctx, w.key)
		if err != nil {
			deps.Logger.Warn().Err(err).Str("pm", w.key).Str("scan", w.scan).
				Msg("board reconcile: could not start the fix of a scan-filed ticket")
			continue
		}
		if ok {
			launched++
			running++
		}
	}
	return launched
}

type waitingFinding struct {
	key   string
	scan  string
	filed time.Time
}

// waitingScanFindings lists the scan-filed tickets no stage has touched yet,
// whose scan is opted in, oldest finding first. A scan files in severity
// order, so oldest first also starts the most severe finding of a run first.
func waitingScanFindings(cards []ReconcileCard, autoFix ScanAutoFixPolicy) []waitingFinding {
	var out []waitingFinding
	for _, card := range cards {
		scan, filed, ok := scanFindingOf(card.Comments)
		if !ok || !untouchedBacklog(card) || !autoFix(card.Key, scan) {
			continue
		}
		out = append(out, waitingFinding{key: card.Key, scan: scan, filed: filed})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].filed.Before(out[j].filed) })
	return out
}

// runningScanFindings counts the scan-filed tickets with a stage running.
func runningScanFindings(cards []ReconcileCard) int {
	n := 0
	for _, card := range cards {
		if _, _, ok := scanFindingOf(card.Comments); !ok {
			continue
		}
		derived := DeriveBoardCard(card.Comments, tracker.CategoryUnstarted, false)
		if derived.Stage != BoardBacklog && derived.State == BoardRunning {
			n++
		}
	}
	return n
}

// untouchedBacklog is a card still in Backlog with nothing running on it. A
// card a person or an earlier run moved, stopped or failed is not here, so
// the pass never restarts work somebody ended: retrying belongs to the retry
// policy, and a stop belongs to the person who made it.
func untouchedBacklog(card ReconcileCard) bool {
	derived := DeriveBoardCard(card.Comments, tracker.CategoryUnstarted, false)
	return derived.Stage == BoardBacklog && derived.State != BoardRunning
}

// scanFindingOf reads the [human:finding] record a scan left on its ticket.
func scanFindingOf(comments []tracker.Comment) (scan string, filed time.Time, ok bool) {
	for _, c := range comments {
		m, parsed := marker.ParseBody(c.Body)
		if !parsed || m.Type != MarkerFinding || m.Fields["scan"] == "" {
			continue
		}
		return m.Fields["scan"], c.Created, true
	}
	return "", time.Time{}, false
}
