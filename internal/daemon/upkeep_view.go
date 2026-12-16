package daemon

import (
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

// UpkeepLogEntry is one line of the log as the pane shows it.
type UpkeepLogEntry struct {
	At       string `json:"at"`
	Area     string `json:"area,omitempty"`
	Scan     string `json:"scan"`
	Event    string `json:"event"`
	Key      string `json:"key,omitempty"`
	Identity string `json:"identity,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// UpkeepViewOf builds the pane's view. Nil when nothing was ever logged, so a
// project that never ran a scan carries no empty section.
func UpkeepViewOf(records []findings.AreaRecord, recent []findings.UpkeepEntry) *UpkeepView {
	if len(records) == 0 && len(recent) == 0 {
		return nil
	}
	view := &UpkeepView{}
	for _, r := range records {
		view.Areas = append(view.Areas, UpkeepAreaRecord(r))
	}
	for _, e := range recent {
		view.Log = append(view.Log, UpkeepLogEntry{
			At: e.At.UTC().Format(time.RFC3339), Area: e.Area, Scan: e.Scan, Event: e.Event,
			Key: e.TicketKey, Identity: e.Identity, Detail: e.Detail,
		})
	}
	return view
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
