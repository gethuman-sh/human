package daemon

import (
	"context"
	"sync"
	"time"

	"github.com/gethuman-sh/human/errors"
	"github.com/gethuman-sh/human/internal/findings"
	"github.com/gethuman-sh/human/internal/marker"
	"github.com/gethuman-sh/human/internal/tracker"
)

// MarkerFinding records which scan filed a ticket and under which finding
// identity. It decorates the card and moves nothing: the ticket starts in the
// same place a hand-filed bug does. What it adds is provenance, so the daemon
// can tell scan-filed work from a person's report.
const MarkerFinding = "finding"

// FindingHeader is the header behind MarkerFinding.
const FindingHeader = "[human:" + MarkerFinding + "]"

// Values of BugCreateResponse.Skipped.
const (
	// SkippedOpen: an earlier scan's ticket for this finding is still open.
	SkippedOpen = "open"
	// SkippedDeclined: an earlier ticket for this finding was closed without
	// a shipped fix.
	SkippedDeclined = "declined"
)

// FindingDeps are the collaborators FileFinding needs.
type FindingDeps struct {
	Ledger    findings.Ledger
	Project   string
	Getter    tracker.Getter
	Commenter tracker.Commenter
	// Create files the ticket on the PM tracker.
	Create func(ctx context.Context, title, description string) (*tracker.Issue, error)
	Now    func() time.Time
}

// FindingRequest is a scan's finding, on its way to becoming a ticket. Bug and
// security filings both carry one.
type FindingRequest struct {
	Title       string
	Description string
	Scan        string
	Finding     string
	// Recurring marks a finding that comes back by design on every run, such
	// as the dependency run's ticket: it is filed again once the earlier
	// ticket is closed, however that happened, and never as a regression.
	Recurring bool
	// Area is the upkeep area a gardening finding names; every other scan's
	// findings belong to the scan's own area.
	Area string
}

// FindingResult is what became of a FindingRequest. Its fields match
// BugCreateResponse and SecurityCreateResponse one for one, so each route
// converts it without restating the outcome.
type FindingResult struct {
	Key          string `json:"key"`
	URL          string `json:"url,omitempty"`
	Skipped      string `json:"skipped,omitempty"`
	RegressionOf string `json:"regression_of,omitempty"`
}

// findingFileMu serialises scan filings: two filings of the same finding that
// both looked the ledger up before either recorded would both file.
var findingFileMu sync.Mutex

// FileFinding files a scan's finding unless an earlier run already did. An open
// earlier ticket and a declined one both mean "file nothing"; a fixed one means
// the finding came back, which is filed as a regression of it.
func FileFinding(ctx context.Context, deps FindingDeps, req FindingRequest) (FindingResult, error) {
	if deps.Ledger == nil {
		// Filing without the ledger would file every finding again on every
		// run, which is worse than filing nothing this once.
		return FindingResult{}, errors.WithDetails("findings ledger unavailable; scan findings are not filed without it", "scan", req.Scan)
	}
	fp, err := findings.Fingerprint(req.Finding)
	if err != nil {
		return FindingResult{}, err
	}

	findingFileMu.Lock()
	defer findingFileMu.Unlock()

	rec, found, err := deps.Ledger.Lookup(ctx, deps.Project, req.Scan, fp)
	if err != nil {
		return FindingResult{}, err
	}
	prior, priorIssue, err := priorFindingOutcome(ctx, deps, rec, found)
	if err != nil {
		return FindingResult{}, err
	}

	action := findings.Decide(prior)
	if req.Recurring {
		action = findings.DecideRecurring(prior)
	}
	if skipped := skippedReason(action); skipped != "" {
		return FindingResult{Key: rec.TicketKey, URL: issueURL(priorIssue), Skipped: skipped}, nil
	}
	regressionOf := ""
	if action == findings.FileRegression {
		regressionOf = rec.TicketKey
	}
	return fileNewFinding(ctx, deps, req, fp, regressionOf)
}

func fileNewFinding(ctx context.Context, deps FindingDeps, req FindingRequest, fp, regressionOf string) (FindingResult, error) {
	description := req.Description
	if regressionOf != "" {
		description += "\n\n_" + regressionOf + " fixed this finding earlier; a later scan found it again._"
	}
	created, err := deps.Create(ctx, req.Title, description)
	if err != nil {
		return FindingResult{}, err
	}
	now := time.Now
	if deps.Now != nil {
		now = deps.Now
	}
	// Recorded before the marker: a ticket the ledger does not know about is
	// filed again on the next run, a ticket without its marker is not.
	if err := deps.Ledger.Put(ctx, findings.Record{
		Project: deps.Project, Scan: req.Scan, Fingerprint: fp, Identity: req.Finding,
		TicketKey: created.Key, Area: findings.AreaOf(req.Scan, req.Area), FiledAt: now(),
	}); err != nil {
		return FindingResult{}, errors.WrapWithDetails(err, "filed a ticket but could not record it", "ticket", created.Key)
	}
	if err := postMarker(ctx, deps.Commenter, created.Key, FindingMarker(req.Scan, fp, regressionOf),
		"scan", "fingerprint", "regression-of"); err != nil {
		return FindingResult{}, errors.WrapWithDetails(err, "filed a ticket but could not post its finding marker", "ticket", created.Key)
	}
	return FindingResult{Key: created.Key, URL: created.URL, RegressionOf: regressionOf}, nil
}

// FindingMarker composes the [human:finding] record for a scan-filed ticket.
func FindingMarker(scan, fingerprint, regressionOf string) marker.Marker {
	f := fields("scan", scan, "fingerprint", fingerprint)
	if regressionOf != "" {
		f["regression-of"] = regressionOf
	}
	return marker.Marker{Type: MarkerFinding, Fields: f}
}

// priorFindingOutcome reads what became of the ticket an earlier run filed. An
// unreadable ticket is an error, never "no prior": treating it as absent would
// file a duplicate every time the tracker has a bad minute.
func priorFindingOutcome(ctx context.Context, deps FindingDeps, rec findings.Record, found bool) (findings.Prior, *tracker.Issue, error) {
	if !found {
		return findings.PriorNone, nil, nil
	}
	issue, err := deps.Getter.GetIssue(ctx, rec.TicketKey)
	if err != nil {
		return findings.PriorNone, nil, errors.WrapWithDetails(err, "could not read the ticket an earlier scan filed for this finding", "ticket", rec.TicketKey)
	}
	if !ticketClosed(issue) {
		return findings.PriorOpen, issue, nil
	}
	comments, err := deps.Commenter.ListComments(ctx, rec.TicketKey)
	if err != nil {
		return findings.PriorNone, nil, errors.WrapWithDetails(err, "could not read the comments of the ticket an earlier scan filed", "ticket", rec.TicketKey)
	}
	if _, shipped := LatestMarkerTime(comments, DeployedHeader); shipped {
		return findings.PriorFixed, issue, nil
	}
	return findings.PriorDeclined, issue, nil
}

func ticketClosed(issue *tracker.Issue) bool {
	return issue.StatusType == tracker.CategoryDone || issue.StatusType == tracker.CategoryClosed
}

func skippedReason(action findings.Action) string {
	switch action {
	case findings.SkipOpen:
		return SkippedOpen
	case findings.SkipDeclined:
		return SkippedDeclined
	default:
		return ""
	}
}

func issueURL(issue *tracker.Issue) string {
	if issue == nil {
		return ""
	}
	return issue.URL
}
