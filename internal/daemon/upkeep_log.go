package daemon

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/gethuman-sh/human/internal/findings"
	"github.com/gethuman-sh/human/internal/marker"
	"github.com/gethuman-sh/human/internal/tracker"
)

// UpkeepLog is where the log of the scan factory's work is kept.
type UpkeepLog interface {
	AppendUpkeep(ctx context.Context, e findings.UpkeepEntry) error
	UnclosedFindings(ctx context.Context) ([]findings.Record, error)
}

// UpkeepTicket is what the log pass reads of a ticket that is not on the board.
type UpkeepTicket struct {
	Closed   bool
	Title    string
	Comments []tracker.Comment
}

// UpkeepTicketReader reads a scan-filed ticket that is not on the board.
type UpkeepTicketReader func(ctx context.Context, key string) (UpkeepTicket, error)

// upkeepReadsPerPass bounds the tracker reads one pass spends on tickets that
// left the board. The first pass after an upgrade may find every ticket a scan
// ever filed unrecorded; reading them all at once would spend the tracker's
// rate limit on history.
const upkeepReadsPerPass = 5

// upkeepReadInterval is how long a ticket read off the board is left before it
// is read again. A closed ticket is read once and recorded closed; one that is
// open but not on the board (filed where the board does not look) is checked
// at this pace rather than every pass.
const upkeepReadInterval = time.Hour

// UpkeepMemo remembers, across passes, which tickets the log pass has already
// read as they are now, so an unchanged ticket costs nothing.
type UpkeepMemo struct {
	mu       sync.Mutex
	comments map[string]int
	readAt   map[string]time.Time
}

// NewUpkeepMemo returns an empty memo.
func NewUpkeepMemo() *UpkeepMemo {
	return &UpkeepMemo{comments: map[string]int{}, readAt: map[string]time.Time{}}
}

func upkeepMemoKey(rec findings.Record) string {
	return rec.Project + "\x00" + rec.TicketKey
}

func (m *UpkeepMemo) unchanged(rec findings.Record, comments int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.comments[upkeepMemoKey(rec)]
	return ok && n == comments
}

func (m *UpkeepMemo) recorded(rec findings.Record, comments int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.comments[upkeepMemoKey(rec)] = comments
}

func (m *UpkeepMemo) readRecently(rec findings.Record, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	at, ok := m.readAt[upkeepMemoKey(rec)]
	return ok && now.Sub(at) < upkeepReadInterval
}

func (m *UpkeepMemo) read(rec findings.Record, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.readAt[upkeepMemoKey(rec)] = now
}

// UpkeepEvent is one thing that happened to a scan-filed ticket, read from the
// marker that records it.
type UpkeepEvent struct {
	At     time.Time
	Event  string
	Detail string
}

// The marker types the log reads, derived from the headers the board already
// matches so the two cannot drift apart.
var (
	markerReadyForReview = headerType(ReadyForReviewHeader)
	markerReviewComplete = headerType(ReviewCompleteHeader)
	markerNoFixNeeded    = headerType(NoFixNeededHeader)
)

func headerType(header string) string {
	return strings.TrimSuffix(strings.TrimPrefix(header, "[human:"), "]")
}

// UpkeepEvents reads what happened to a ticket from its markers, oldest first.
// Markers are the record the pipeline already keeps, so the log needs no
// writer of its own in any stage and covers tickets filed before it existed.
func UpkeepEvents(comments []tracker.Comment) []UpkeepEvent {
	var out []UpkeepEvent
	for _, c := range comments {
		m, ok := marker.ParseBody(c.Body)
		if !ok {
			continue
		}
		if ev, ok := upkeepEventOf(m); ok {
			ev.At = c.Created
			out = append(out, ev)
		}
	}
	return out
}

func upkeepEventOf(m marker.Marker) (UpkeepEvent, bool) {
	switch m.Type {
	case MarkerFinding:
		detail := ""
		if of := m.Fields["regression-of"]; of != "" {
			detail = "regression of " + of
		}
		return UpkeepEvent{Event: findings.EventFiled, Detail: detail}, true
	case markerReadyForReview:
		return UpkeepEvent{Event: findings.EventFixed, Detail: m.Fields["branch"]}, true
	case markerReviewComplete:
		verdict := m.Fields["verdict"]
		if VerdictFailed(verdict) {
			return UpkeepEvent{Event: findings.EventReviewFailed, Detail: verdict}, true
		}
		return UpkeepEvent{Event: findings.EventReviewPassed, Detail: verdict}, true
	case MarkerImplementationFailed:
		return UpkeepEvent{Event: findings.EventFixFailed, Detail: m.Fields["kind"]}, true
	case markerNoFixNeeded:
		return UpkeepEvent{Event: findings.EventNoFix, Detail: m.Fields["verdict"]}, true
	case MarkerDeployed:
		return UpkeepEvent{Event: findings.EventMerged, Detail: m.Fields["pr"]}, true
	case MarkerDeployFailed:
		return UpkeepEvent{Event: findings.EventDeployFailed}, true
	}
	return UpkeepEvent{}, false
}

// reconcileUpkeepLog records in the upkeep log what happened to every
// scan-filed ticket whose closing it has not recorded yet. A ticket on the
// board is read from the card the pass already holds; one that left it is read
// from the tracker, a few per pass, and recorded closed when it is.
func reconcileUpkeepLog(ctx context.Context, all []ReconcileCard, deps ReconcileDeps, now time.Time) int {
	if deps.UpkeepLog == nil || deps.UpkeepMemo == nil {
		return 0
	}
	records, err := deps.UpkeepLog.UnclosedFindings(ctx)
	if err != nil {
		deps.Logger.Warn().Err(err).Msg("upkeep log: cannot list the scan-filed tickets")
		return 0
	}
	onBoard := make(map[string]ReconcileCard, len(all))
	for _, card := range all {
		onBoard[card.Key] = card
	}
	recorded, reads := 0, 0
	for _, rec := range records {
		if card, ok := onBoard[rec.TicketKey]; ok && upkeepSameProject(deps, rec) {
			if deps.UpkeepMemo.unchanged(rec, len(card.Comments)) {
				continue
			}
			if appendUpkeepEvents(ctx, deps, rec, UpkeepTicket{Title: card.Title, Comments: card.Comments}, now) {
				deps.UpkeepMemo.recorded(rec, len(card.Comments))
				recorded++
			}
			continue
		}
		if deps.ReadTicket == nil || reads >= upkeepReadsPerPass || deps.UpkeepMemo.readRecently(rec, now) {
			continue
		}
		reads++
		deps.UpkeepMemo.read(rec, now)
		ticket, err := deps.ReadTicket(ctx, rec.TicketKey)
		if err != nil {
			deps.Logger.Debug().Err(err).Str("pm", rec.TicketKey).Msg("upkeep log: cannot read a scan-filed ticket off the board")
			continue
		}
		if appendUpkeepEvents(ctx, deps, rec, ticket, now) {
			recorded++
		}
	}
	return recorded
}

// upkeepSameProject guards against two projects whose ticket keys collide: a
// card is only this record's card if it belongs to the record's project.
func upkeepSameProject(deps ReconcileDeps, rec findings.Record) bool {
	return deps.UpkeepProject == nil || deps.UpkeepProject(rec.TicketKey) == rec.Project
}

// appendUpkeepEvents writes a ticket's events, and its closing when it is
// closed. It reports whether every write landed: a ticket with a failed write
// is read again next pass, and the log keeps each event once however often it
// is written.
func appendUpkeepEvents(ctx context.Context, deps ReconcileDeps, rec findings.Record, ticket UpkeepTicket, now time.Time) bool {
	area := rec.Area
	if area == "" {
		area = findings.AreaOf(rec.Scan, "")
	}
	entry := func(ev UpkeepEvent) findings.UpkeepEntry {
		return findings.UpkeepEntry{
			Project: rec.Project, At: ev.At, Area: area, Scan: rec.Scan, Event: ev.Event,
			TicketKey: rec.TicketKey, Title: ticket.Title, Identity: rec.Identity, Detail: ev.Detail,
		}
	}
	events := UpkeepEvents(ticket.Comments)
	if ticket.Closed {
		events = append(events, UpkeepEvent{At: now, Event: findings.EventClosed})
	}
	ok := true
	for _, ev := range events {
		if err := deps.UpkeepLog.AppendUpkeep(ctx, entry(ev)); err != nil {
			deps.Logger.Warn().Err(err).Str("pm", rec.TicketKey).Msg("upkeep log: cannot record an event")
			ok = false
		}
	}
	return ok
}
