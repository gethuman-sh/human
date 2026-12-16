package daemon

import (
	"context"
	"sort"
	"sync"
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

// scanStartWindow is how long a start by these passes is remembered. A start
// returns before the stage has written its first marker (the deploy stage runs
// in the background), and in that gap the card still reads as waiting; without
// the memory the next pass would start the same work a second time.
const scanStartWindow = 10 * time.Minute

// ScanStartMemory remembers which tickets the scan passes started recently. A
// nil memory remembers nothing.
type ScanStartMemory struct {
	mu sync.Mutex
	at map[string]time.Time
}

// NewScanStartMemory returns an empty memory.
func NewScanStartMemory() *ScanStartMemory {
	return &ScanStartMemory{at: map[string]time.Time{}}
}

func (m *ScanStartMemory) recent(key string, now time.Time) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	at, ok := m.at[key]
	return ok && now.Sub(at) < scanStartWindow
}

func (m *ScanStartMemory) mark(key string, now time.Time) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, at := range m.at {
		if now.Sub(at) >= scanStartWindow {
			delete(m.at, k)
		}
	}
	m.at[key] = now
}

// reconcileScanDeploys starts the deploy of every scan-filed ticket whose
// review passed: the pull request, the machine review loop, CI and the merge.
// It is not capped: finishing work is what frees a slot for new work. The
// deploy transition refuses a blocking verdict and waits for the checkout on
// its own; this pass only declines to ask when the answer is known to be no.
func reconcileScanDeploys(ctx context.Context, drivable DrivableCards, deps ReconcileDeps, now time.Time) int {
	if deps.StartScanDeploy == nil || deps.ScanAutoFix == nil {
		return 0
	}
	launched := 0
	for _, card := range drivable.cards {
		scan, _, ok := scanFindingOf(card.Comments)
		if !ok || !reviewPassed(card) || !deps.ScanAutoFix(card.Key, scan) {
			continue
		}
		memoKey := card.Key + "/deploy"
		if deps.ScanStarts.recent(memoKey, now) {
			continue
		}
		started, err := deps.StartScanDeploy(ctx, card.Key)
		if err != nil {
			deps.Logger.Warn().Err(err).Str("pm", card.Key).Str("scan", scan).
				Msg("board reconcile: could not start the deploy of a reviewed scan-filed ticket")
			continue
		}
		if started {
			deps.ScanStarts.mark(memoKey, now)
			launched++
		}
	}
	return launched
}

// reviewPassed is a card whose review finished with a verdict that does not
// block it, the state a person would otherwise answer with the Deploy gesture.
func reviewPassed(card ReconcileCard) bool {
	derived := DeriveBoardCard(card.Comments, tracker.CategoryUnstarted, false)
	return derived.Stage == BoardVerification && derived.State == BoardDone &&
		derived.Verdict != "" && !VerdictFailed(derived.Verdict)
}

// reconcileScanFindings starts the fix of waiting scan-filed tickets, oldest
// first, until ScanFixConcurrency scan-filed tickets are running. The running
// count is taken over every open card, not only the drivable ones, because the
// cap is about what this pipeline has in flight, wherever it runs.
func reconcileScanFindings(ctx context.Context, all []ReconcileCard, drivable DrivableCards, deps ReconcileDeps, now time.Time) int {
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
		memoKey := w.key + "/fix"
		if deps.ScanStarts.recent(memoKey, now) {
			// Started a moment ago and not yet showing it: it holds its slot.
			running++
			continue
		}
		ok, err := deps.StartScanFix(ctx, w.key)
		if err != nil {
			deps.Logger.Warn().Err(err).Str("pm", w.key).Str("scan", w.scan).
				Msg("board reconcile: could not start the fix of a scan-filed ticket")
			continue
		}
		if ok {
			deps.ScanStarts.mark(memoKey, now)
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
// filingScan is the scan that filed the ticket, or "" for one a person filed.
func filingScan(comments []tracker.Comment) string {
	scan, _, _ := scanFindingOf(comments)
	return scan
}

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
