package daemon

import (
	"strings"
	"time"

	"github.com/gethuman-sh/human/internal/findings"
)

// UpkeepView is the scan factory's log and each area's record, for the Bugs
// pane: what the scans ran, what they filed and what became of it.
type UpkeepView struct {
	Areas []UpkeepAreaRecord `json:"areas,omitempty"`
	// Log is the newest entries, newest first.
	Log []UpkeepLogEntry `json:"log,omitempty"`
}

// UpkeepAreaRecord is what became of one area's tickets; see
// findings.AreaRecord for what each count means.
type UpkeepAreaRecord struct {
	Area      string `json:"area"`
	Filed     int    `json:"filed"`
	Merged    int    `json:"merged"`
	NotNeeded int    `json:"notNeeded"`
	Rejected  int    `json:"rejected"`
	FixFailed int    `json:"fixFailed"`
	Open      int    `json:"open"`
}

// UpkeepLogEntry is one line of the log as the pane shows it. Text says what
// happened in plain words and Title says which ticket it happened to; the
// rest is for a reader who wants the detail behind the line.
type UpkeepLogEntry struct {
	At       string `json:"at"`
	Area     string `json:"area,omitempty"`
	Scan     string `json:"scan"`
	Event    string `json:"event"`
	Text     string `json:"text"`
	Key      string `json:"key,omitempty"`
	Title    string `json:"title,omitempty"`
	Identity string `json:"identity,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// UpkeepViewOf builds the pane's view from every ticket entry (for the
// records) and the newest entries (for the log). Nil when nothing was ever
// logged, so a project that never ran a scan carries no empty section.
func UpkeepViewOf(tickets, recent []findings.UpkeepEntry) *UpkeepView {
	records := findings.AreaRecords(tickets)
	if len(records) == 0 && len(recent) == 0 {
		return nil
	}
	settled := settledTickets(tickets)
	view := &UpkeepView{}
	for _, r := range records {
		view.Areas = append(view.Areas, UpkeepAreaRecord(r))
	}
	for _, e := range recent {
		// A ticket closes after its fix merged, or after it was found to need
		// none; the line that said so already told the reader it was done.
		if e.Event == findings.EventClosed && settled[e.TicketKey] {
			continue
		}
		view.Log = append(view.Log, UpkeepLogEntry{
			At: e.At.UTC().Format(time.RFC3339), Area: e.Area, Scan: e.Scan, Event: e.Event,
			Text: UpkeepText(e.Scan, e.Event, e.Detail), Key: e.TicketKey, Title: e.Title,
			Identity: e.Identity, Detail: e.Detail,
		})
	}
	return view
}

// settledTickets are the tickets whose fix merged or that needed none.
func settledTickets(entries []findings.UpkeepEntry) map[string]bool {
	out := map[string]bool{}
	for _, e := range entries {
		if e.Event == findings.EventMerged || e.Event == findings.EventNoFix {
			out[e.TicketKey] = true
		}
	}
	return out
}

// scanNames are the scans as a person calls them.
var scanNames = map[string]string{
	"findbugs":     "Bug scan",
	"security":     "Security scan",
	"deps":         "Dependency check",
	"deps-refused": "Dependency check",
	"gardening":    "Gardening scan",
}

// fixFailures says in words why a fix stopped, by the implementation-failed
// kind (marker.BlockerKinds).
var fixFailures = map[string]string{
	"exhausted-fix-rounds":     "ran out of attempts",
	"missing-permission":       "lacked a permission it needs",
	"unavailable-dependency":   "something it needs was unavailable",
	"conflicting-requirements": "the requirements conflict",
}

// noFixReasons says in words why a ticket needs no fix, by its verdict.
var noFixReasons = map[string]string{
	"not-a-bug":      "not a bug",
	"not-a-vuln":     "not a vulnerability",
	"undetermined":   "could not be confirmed",
	"finding-gone":   "the problem is already gone",
	"nothing-landed": "no upgrade could be applied",
}

// UpkeepText says what a log entry records, in a few plain words: no branch
// names, commit hashes or verdict codes. Those stay on the entry for a reader
// who wants them.
func UpkeepText(scan, event, detail string) string {
	switch event {
	case findings.EventRun:
		return scanName(scan) + ": " + runScope(detail)
	case findings.EventRunStopped:
		return scanName(scan) + ": stopped before finishing; the next run covers what it missed"
	case findings.EventFiled:
		if of, ok := strings.CutPrefix(detail, "regression of "); ok {
			return "Filed again: it came back after the fix in " + of
		}
		return "Filed"
	case findings.EventFixed:
		return "Fix ready for review"
	case findings.EventReviewPassed:
		return "Passed review"
	case findings.EventReviewFailed:
		return "Failed review"
	case findings.EventFixFailed:
		return withReason("Fix failed", fixFailures[detail])
	case findings.EventNoFix:
		return withReason("No fix needed", noFixReasons[detail])
	case findings.EventMerged:
		return "Fix merged"
	case findings.EventDeployFailed:
		return "Merge failed"
	case findings.EventClosed:
		return "Closed without a fix"
	}
	return event
}

func scanName(scan string) string {
	if name, ok := scanNames[scan]; ok {
		return name
	}
	return scan + " scan"
}

func runScope(detail string) string {
	if strings.HasPrefix(detail, "changes since") {
		return "checked the changes since its last run"
	}
	return "checked the whole codebase"
}

func withReason(text, reason string) string {
	if reason == "" {
		return text
	}
	return text + ": " + reason
}

// ScanRunEntry is the log entry for a scan's start: a full sweep, or a run over
// the changes since a commit.
func ScanRunEntry(project, scan, since string, at time.Time) findings.UpkeepEntry {
	detail := "full sweep"
	if since != "" {
		detail = "changes since " + shortSHA(since)
	}
	return findings.UpkeepEntry{
		Project: project, At: at, Area: findings.AreaOf(scan, ""), Scan: scan,
		Event: findings.EventRun, Detail: detail,
	}
}

func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
