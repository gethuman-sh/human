package findings

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/gethuman-sh/human/errors"
)

// The upkeep areas. Each scan's findings belong to one, and the log keeps a
// record per area, so a person can judge each kind of upkeep by what became of
// its work rather than by how many tickets it opened.
const (
	AreaArchitecture    = "architecture"
	AreaMaintainability = "maintainability"
	AreaPerformance     = "performance"
	AreaBugs            = "bugs"
	AreaSecurity        = "security"
	AreaDependencies    = "dependencies"
)

// Areas lists every area in the order the board shows them.
var Areas = []string{AreaArchitecture, AreaMaintainability, AreaPerformance, AreaBugs, AreaSecurity, AreaDependencies}

// GardeningAreas are the areas a gardening finding names for itself. Gardening
// runs several lenses at once, so only the finding knows which one it came from.
var GardeningAreas = []string{AreaArchitecture, AreaMaintainability, AreaPerformance}

// scanAreas are the scans whose every finding belongs to one area.
var scanAreas = map[string]string{
	"findbugs":     AreaBugs,
	"security":     AreaSecurity,
	"deps":         AreaDependencies,
	"deps-refused": AreaDependencies,
}

// AreaOf is the area of a finding a scan filed: the scan's own area, or for
// gardening the area the finding named. "" when neither says.
func AreaOf(scan, area string) string {
	if a, ok := scanAreas[scan]; ok {
		return a
	}
	if contains(GardeningAreas, area) {
		return area
	}
	return ""
}

// ValidateArea checks the area a filing names. Gardening must name one of its
// areas, because nothing else can tell them apart; every other scan has one
// area, so naming another is a mistake rather than extra information.
func ValidateArea(scan, area string) error {
	if scan == "gardening" {
		if !contains(GardeningAreas, area) {
			return errors.WithDetails("a gardening finding must name its area: "+strings.Join(GardeningAreas, ", "), "area", area)
		}
		return nil
	}
	if area == "" || area == scanAreas[scan] {
		return nil
	}
	return errors.WithDetails("this scan's findings belong to one area; leave the area out", "scan", scan, "area", area)
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// The events of the upkeep log. The run events belong to a scan; every other
// event belongs to the ticket a scan filed.
const (
	EventRun          = "run"
	EventRunStopped   = "run-stopped"
	EventFiled        = "filed"
	EventFixed        = "fixed"
	EventReviewPassed = "review-passed"
	EventReviewFailed = "review-failed"
	EventFixFailed    = "fix-failed"
	EventNoFix        = "no-fix"
	EventMerged       = "merged"
	EventDeployFailed = "deploy-failed"
	EventClosed       = "closed"
)

// UpkeepEntry is one line of the upkeep log.
type UpkeepEntry struct {
	Project   string
	At        time.Time
	Area      string
	Scan      string
	Event     string
	TicketKey string
	// Title is the ticket's title when the entry was written, so the log
	// reads without opening the tracker.
	Title    string
	Identity string
	Detail   string
}

const upkeepSchema = `CREATE TABLE IF NOT EXISTS upkeep_log (
	project    TEXT NOT NULL DEFAULT '',
	at         TEXT NOT NULL,
	area       TEXT NOT NULL DEFAULT '',
	scan       TEXT NOT NULL,
	event      TEXT NOT NULL,
	ticket_key TEXT NOT NULL DEFAULT '',
	identity   TEXT NOT NULL DEFAULT '',
	detail     TEXT NOT NULL DEFAULT '',
	UNIQUE (project, scan, ticket_key, event, at)
)`

const upkeepIndex = `CREATE INDEX IF NOT EXISTS upkeep_log_ticket ON upkeep_log (project, ticket_key)`

// AppendUpkeep adds an entry to the log. The same event of the same ticket at
// the same moment is kept once, so whoever writes the log may report what it
// sees again without doubling it.
func (l *SQLiteLedger) AppendUpkeep(ctx context.Context, e UpkeepEntry) error {
	_, err := l.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO upkeep_log (project, at, area, scan, event, ticket_key, title, identity, detail)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Project, e.At.UTC().Format(time.RFC3339), e.Area, e.Scan, e.Event, e.TicketKey, e.Title, e.Identity, e.Detail)
	if err != nil {
		return errors.WrapWithDetails(err, "append upkeep log", "event", e.Event, "ticket", e.TicketKey)
	}
	return nil
}

// RecentUpkeep returns a project's newest log entries, newest first.
func (l *SQLiteLedger) RecentUpkeep(ctx context.Context, project string, limit int) ([]UpkeepEntry, error) {
	rows, err := l.db.QueryContext(ctx,
		`SELECT at, area, scan, event, ticket_key, title, identity, detail FROM upkeep_log
		 WHERE project = ? ORDER BY at DESC, rowid DESC LIMIT ?`, project, limit)
	if err != nil {
		return nil, errors.WrapWithDetails(err, "read upkeep log")
	}
	defer func() { _ = rows.Close() }()
	return scanUpkeep(rows, project)
}

// TicketUpkeep returns every entry of a project's scan-filed tickets, oldest
// first, which is what each area's record is computed from.
func (l *SQLiteLedger) TicketUpkeep(ctx context.Context, project string) ([]UpkeepEntry, error) {
	rows, err := l.db.QueryContext(ctx,
		`SELECT at, area, scan, event, ticket_key, title, identity, detail FROM upkeep_log
		 WHERE project = ? AND ticket_key != '' ORDER BY at, rowid`, project)
	if err != nil {
		return nil, errors.WrapWithDetails(err, "read upkeep log")
	}
	defer func() { _ = rows.Close() }()
	return scanUpkeep(rows, project)
}

func scanUpkeep(rows *sql.Rows, project string) ([]UpkeepEntry, error) {
	var out []UpkeepEntry
	for rows.Next() {
		e := UpkeepEntry{Project: project}
		var at string
		if err := rows.Scan(&at, &e.Area, &e.Scan, &e.Event, &e.TicketKey, &e.Title, &e.Identity, &e.Detail); err != nil {
			return nil, errors.WrapWithDetails(err, "read upkeep entry")
		}
		parsed, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, errors.WrapWithDetails(err, "parse upkeep entry time", "value", at)
		}
		e.At = parsed
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.WrapWithDetails(err, "read upkeep log")
	}
	return out, nil
}

// UnclosedFindings returns the scan-filed tickets, across projects, whose
// closing the log has not recorded yet: the ones still to watch.
func (l *SQLiteLedger) UnclosedFindings(ctx context.Context) ([]Record, error) {
	rows, err := l.db.QueryContext(ctx,
		`SELECT f.project, f.scan, f.fingerprint, f.identity, f.ticket_key, f.area, f.filed_at FROM findings f
		 WHERE NOT EXISTS (SELECT 1 FROM upkeep_log u
		   WHERE u.project = f.project AND u.ticket_key = f.ticket_key AND u.event = ?)
		 ORDER BY f.filed_at, f.rowid`, EventClosed)
	if err != nil {
		return nil, errors.WrapWithDetails(err, "list unclosed findings")
	}
	defer func() { _ = rows.Close() }()
	var out []Record
	for rows.Next() {
		var rec Record
		var filedAt string
		if err := rows.Scan(&rec.Project, &rec.Scan, &rec.Fingerprint, &rec.Identity, &rec.TicketKey, &rec.Area, &filedAt); err != nil {
			return nil, errors.WrapWithDetails(err, "read finding")
		}
		if rec.FiledAt, err = time.Parse(time.RFC3339, filedAt); err != nil {
			return nil, errors.WrapWithDetails(err, "parse finding time", "value", filedAt)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.WrapWithDetails(err, "list unclosed findings")
	}
	return out, nil
}

// AreaRecord is what became of the tickets one area filed. Each ticket counts
// once, by its furthest outcome.
type AreaRecord struct {
	Area string
	// Filed is every ticket the area filed.
	Filed int
	// Merged tickets shipped their fix.
	Merged int
	// NotNeeded tickets closed because the finding was gone by the time the
	// fix ran, or the run had nothing to land.
	NotNeeded int
	// Rejected tickets closed without a fix because the finding was judged
	// wrong or not worth fixing, by the pipeline or by a person.
	Rejected int
	// FixFailed tickets had a fix that failed or could not prove itself at
	// least once, whatever happened next.
	FixFailed int
	// Open tickets are still on the board.
	Open int
}

// notNeededVerdicts are the no-fix verdicts that say the finding stopped
// mattering, not that it was wrong.
var notNeededVerdicts = []string{"finding-gone", "nothing-landed"}

// ticketOutcome is what the log says about one ticket.
type ticketOutcome struct {
	area                          string
	filed, merged, closed, failed bool
	noFix                         string
}

func (t *ticketOutcome) apply(e UpkeepEntry) {
	if t.area == "" {
		t.area = e.Area
	}
	switch e.Event {
	case EventFiled:
		t.filed = true
	case EventMerged:
		t.merged = true
	case EventClosed:
		t.closed = true
	case EventFixFailed:
		t.failed = true
	case EventNoFix:
		t.noFix = e.Detail
	}
}

// count adds the ticket to its area's record, by its furthest outcome.
func (t *ticketOutcome) count(r *AreaRecord) {
	r.Filed++
	if t.failed {
		r.FixFailed++
	}
	switch {
	case t.merged:
		r.Merged++
	case !t.closed:
		r.Open++
	case contains(notNeededVerdicts, t.noFix):
		r.NotNeeded++
	default:
		r.Rejected++
	}
}

// AreaRecords computes each area's record from the log's ticket entries, in
// the order of Areas. An area that filed nothing is left out, and so is a
// ticket with no filed entry or no area: it cannot be credited to anyone.
func AreaRecords(entries []UpkeepEntry) []AreaRecord {
	tickets := map[string]*ticketOutcome{}
	var order []string
	for _, e := range entries {
		t, ok := tickets[e.TicketKey]
		if !ok {
			t = &ticketOutcome{}
			tickets[e.TicketKey] = t
			order = append(order, e.TicketKey)
		}
		t.apply(e)
	}
	records := map[string]*AreaRecord{}
	for _, key := range order {
		t := tickets[key]
		if !t.filed || t.area == "" {
			continue
		}
		if records[t.area] == nil {
			records[t.area] = &AreaRecord{Area: t.area}
		}
		t.count(records[t.area])
	}
	var out []AreaRecord
	for _, area := range Areas {
		if r, ok := records[area]; ok {
			out = append(out, *r)
		}
	}
	return out
}
