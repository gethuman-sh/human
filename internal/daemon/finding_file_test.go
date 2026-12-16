package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gethuman-sh/human/errors"
	"github.com/gethuman-sh/human/internal/findings"
	"github.com/gethuman-sh/human/internal/marker"
	"github.com/gethuman-sh/human/internal/tracker"
)

type findingTracker struct {
	issues   map[string]*tracker.Issue
	comments map[string][]tracker.Comment
	getErr   error
	listErr  error
	addErr   error
	created  []tracker.Issue
}

func newFindingTracker() *findingTracker {
	return &findingTracker{issues: map[string]*tracker.Issue{}, comments: map[string][]tracker.Comment{}}
}

func (f *findingTracker) GetIssue(_ context.Context, key string) (*tracker.Issue, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	if is, ok := f.issues[key]; ok {
		return is, nil
	}
	return nil, errors.WithDetails("not found", "key", key)
}

func (f *findingTracker) ListComments(_ context.Context, key string) ([]tracker.Comment, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.comments[key], nil
}

func (f *findingTracker) AddComment(_ context.Context, key, body string) (*tracker.Comment, error) {
	if f.addErr != nil {
		return nil, f.addErr
	}
	c := tracker.Comment{Body: body, Created: time.Unix(100, 0)}
	f.comments[key] = append(f.comments[key], c)
	return &c, nil
}

func (f *findingTracker) create(_ context.Context, title, description string) (*tracker.Issue, error) {
	key := "SC-" + string(rune('A'+len(f.created)))
	is := tracker.Issue{Key: key, Title: title, Description: description, URL: "https://t/" + key}
	f.created = append(f.created, is)
	f.issues[key] = &is
	return &is, nil
}

type failingLedger struct {
	lookupErr, putErr error
}

func (l failingLedger) Lookup(context.Context, string, string, string) (findings.Record, bool, error) {
	return findings.Record{}, false, l.lookupErr
}

func (l failingLedger) Put(context.Context, findings.Record) error { return l.putErr }

func findingFixture(t *testing.T) (*findingTracker, *findings.SQLiteLedger, FindingDeps) {
	t.Helper()
	ft := newFindingTracker()
	l, err := findings.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	return ft, l, FindingDeps{Ledger: l, Getter: ft, Commenter: ft, Create: ft.create,
		Now: func() time.Time { return time.Unix(50, 0) }}
}

var findingReq = FindingRequest{
	Title: "Lost update", Description: "two saves race",
	Scan: "findbugs", Finding: "internal/store/save.go::Store.Save::concurrency",
}

func TestFileFinding_newFindingFilesRecordsAndMarks(t *testing.T) {
	ctx := context.Background()
	ft, l, deps := findingFixture(t)

	resp, err := FileFinding(ctx, deps, findingReq)
	require.NoError(t, err)
	assert.Equal(t, FindingResult{Key: "SC-A", URL: "https://t/SC-A"}, resp)

	fp, _ := findings.Fingerprint(findingReq.Finding)
	rec, found, err := l.Lookup(ctx, "", "findbugs", fp)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "SC-A", rec.TicketKey)

	require.Len(t, ft.comments["SC-A"], 1)
	m, ok := marker.ParseBody(ft.comments["SC-A"][0].Body)
	require.True(t, ok)
	assert.Equal(t, MarkerFinding, m.Type)
	assert.Equal(t, "findbugs", m.Fields["scan"])
	assert.Equal(t, fp, m.Fields["fingerprint"])
	assert.NoError(t, marker.Validate(m))
}

// The daily run must not file the same finding again while its ticket is open,
// even when the agent spells the identity differently.
func TestFileFinding_openPriorFilesNothing(t *testing.T) {
	ctx := context.Background()
	ft, _, deps := findingFixture(t)
	_, err := FileFinding(ctx, deps, findingReq)
	require.NoError(t, err)

	again := findingReq
	again.Finding = "Internal/store/save.go::store.save::Concurrency"
	again.Title = "A differently worded title"
	resp, err := FileFinding(ctx, deps, again)
	require.NoError(t, err)
	assert.Equal(t, FindingResult{Key: "SC-A", URL: "https://t/SC-A", Skipped: SkippedOpen}, resp)
	assert.Len(t, ft.created, 1)
}

// A ticket closed without a shipped fix was a judgement; refiling it every day
// would overrule it by attrition.
func TestFileFinding_declinedPriorFilesNothing(t *testing.T) {
	ctx := context.Background()
	ft, _, deps := findingFixture(t)
	_, err := FileFinding(ctx, deps, findingReq)
	require.NoError(t, err)
	ft.issues["SC-A"].StatusType = tracker.CategoryClosed

	resp, err := FileFinding(ctx, deps, findingReq)
	require.NoError(t, err)
	assert.Equal(t, SkippedDeclined, resp.Skipped)
	assert.Equal(t, "SC-A", resp.Key)
	assert.Len(t, ft.created, 1)
}

func TestFileFinding_fixedPriorFilesRegression(t *testing.T) {
	ctx := context.Background()
	ft, l, deps := findingFixture(t)
	_, err := FileFinding(ctx, deps, findingReq)
	require.NoError(t, err)
	ft.issues["SC-A"].StatusType = tracker.CategoryDone
	ft.comments["SC-A"] = append(ft.comments["SC-A"], tracker.Comment{Body: DeployedBody("https://pr/1"), Created: time.Unix(200, 0)})

	resp, err := FileFinding(ctx, deps, findingReq)
	require.NoError(t, err)
	assert.Equal(t, FindingResult{Key: "SC-B", URL: "https://t/SC-B", RegressionOf: "SC-A"}, resp)
	assert.Contains(t, ft.created[1].Description, "SC-A fixed this finding earlier")

	m, ok := marker.ParseBody(ft.comments["SC-B"][0].Body)
	require.True(t, ok)
	assert.Equal(t, "SC-A", m.Fields["regression-of"])

	fp, _ := findings.Fingerprint(findingReq.Finding)
	rec, _, err := l.Lookup(ctx, "", "findbugs", fp)
	require.NoError(t, err)
	assert.Equal(t, "SC-B", rec.TicketKey, "the regression ticket now carries the finding")
}

// An unreadable earlier ticket must not read as "never filed": that would file
// a duplicate every time the tracker has a bad minute.
func TestFileFinding_unreadablePriorErrorsWithoutFiling(t *testing.T) {
	ctx := context.Background()
	ft, _, deps := findingFixture(t)
	_, err := FileFinding(ctx, deps, findingReq)
	require.NoError(t, err)

	ft.getErr = errors.WithDetails("tracker down")
	_, err = FileFinding(ctx, deps, findingReq)
	require.Error(t, err)

	ft.getErr = nil
	ft.issues["SC-A"].StatusType = tracker.CategoryDone
	ft.listErr = errors.WithDetails("comments down")
	_, err = FileFinding(ctx, deps, findingReq)
	require.Error(t, err)
	assert.Len(t, ft.created, 1)
}

func TestFileFinding_refusesWithoutLedger(t *testing.T) {
	_, _, deps := findingFixture(t)
	deps.Ledger = nil
	_, err := FileFinding(context.Background(), deps, findingReq)
	require.Error(t, err)
}

func TestFileFinding_failurePaths(t *testing.T) {
	ctx := context.Background()

	ft, _, deps := findingFixture(t)
	deps.Ledger = failingLedger{lookupErr: errors.WithDetails("db locked")}
	_, err := FileFinding(ctx, deps, findingReq)
	require.Error(t, err)
	assert.Empty(t, ft.created)

	ft, _, deps = findingFixture(t)
	deps.Ledger = failingLedger{putErr: errors.WithDetails("disk full")}
	_, err = FileFinding(ctx, deps, findingReq)
	require.Error(t, err)
	assert.Empty(t, ft.comments, "no marker on a ticket the ledger failed to record")

	ft, _, deps = findingFixture(t)
	ft.addErr = errors.WithDetails("comment refused")
	_, err = FileFinding(ctx, deps, findingReq)
	require.Error(t, err)

	_, _, deps = findingFixture(t)
	deps.Create = func(context.Context, string, string) (*tracker.Issue, error) {
		return nil, errors.WithDetails("tracker refused")
	}
	_, err = FileFinding(ctx, deps, findingReq)
	require.Error(t, err)

	_, _, deps = findingFixture(t)
	bad := findingReq
	bad.Finding = "   "
	_, err = FileFinding(ctx, deps, bad)
	require.Error(t, err)
}

func TestValidateBugCreate_findingOrigin(t *testing.T) {
	assert.NoError(t, ValidateBugCreate(BugCreateRequest{Title: "t"}))
	assert.NoError(t, ValidateBugCreate(BugCreateRequest{Title: "t", Scan: "findbugs", Finding: "a::b::c"}))
	assert.Error(t, ValidateBugCreate(BugCreateRequest{Title: "t", Scan: "findbugs"}))
	assert.Error(t, ValidateBugCreate(BugCreateRequest{Title: "t", Finding: "a::b::c"}))
	assert.Error(t, ValidateBugCreate(BugCreateRequest{Title: "t", Scan: "Find Bugs", Finding: "a"}))
	assert.Error(t, ValidateBugCreate(BugCreateRequest{Title: "t", Recurring: true}))
	assert.NoError(t, ValidateBugCreate(BugCreateRequest{Title: "t", Scan: "deps", Finding: "run", Recurring: true}))
	assert.NoError(t, ValidateBugCreate(BugCreateRequest{Title: "t", Scan: "gardening", Finding: "a::b", Area: "performance"}))
	assert.Error(t, ValidateBugCreate(BugCreateRequest{Title: "t", Scan: "gardening", Finding: "a::b"}), "gardening must name its area")
	assert.Error(t, ValidateBugCreate(BugCreateRequest{Title: "t", Area: "performance"}), "an area without a scan has nothing to belong to")
}

func TestValidateSecurityCreate_findingOrigin(t *testing.T) {
	assert.NoError(t, ValidateSecurityCreate(SecurityCreateRequest{Title: "t", Scan: "security", Finding: "a::b::A03"}))
	assert.Error(t, ValidateSecurityCreate(SecurityCreateRequest{Title: "t", Scan: "security"}))
}

// Both routes hand the same finding to FileFinding.
func TestAsFinding(t *testing.T) {
	want := FindingRequest{Title: "t", Description: "d", Scan: "s", Finding: "f", Recurring: true, Area: "a"}
	assert.Equal(t, want, BugCreateRequest{Title: "t", Description: "d", Scan: "s", Finding: "f", Recurring: true, Area: "a"}.AsFinding())
	assert.Equal(t, want, SecurityCreateRequest{Title: "t", Description: "d", Scan: "s", Finding: "f", Recurring: true, Area: "a"}.AsFinding())
}

// The dependency run's ticket: one at a time, and a closed one, shipped or
// not, never blocks the next run and never reads as a regression.
func TestFileFinding_recurringFilesAgainOnceClosed(t *testing.T) {
	ctx := context.Background()
	ft, _, deps := findingFixture(t)
	req := FindingRequest{Title: "Upgrade dependencies", Scan: "deps", Finding: "dependency upgrades", Recurring: true}
	_, err := FileFinding(ctx, deps, req)
	require.NoError(t, err)

	resp, err := FileFinding(ctx, deps, req)
	require.NoError(t, err)
	assert.Equal(t, SkippedOpen, resp.Skipped, "one ticket at a time")

	ft.issues["SC-A"].StatusType = tracker.CategoryClosed
	resp, err = FileFinding(ctx, deps, req)
	require.NoError(t, err)
	assert.Equal(t, FindingResult{Key: "SC-B", URL: "https://t/SC-B"}, resp, "closed without a fix files again")

	ft.issues["SC-B"].StatusType = tracker.CategoryDone
	ft.comments["SC-B"] = append(ft.comments["SC-B"], tracker.Comment{Body: DeployedBody("https://pr/2"), Created: time.Unix(300, 0)})
	resp, err = FileFinding(ctx, deps, req)
	require.NoError(t, err)
	assert.Empty(t, resp.RegressionOf, "a shipped run is not regressed by the next one")
	assert.NotContains(t, ft.created[2].Description, "fixed this finding earlier")
}
