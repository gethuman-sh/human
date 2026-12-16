package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gethuman-sh/human/errors"
	"github.com/gethuman-sh/human/internal/config"
	"github.com/gethuman-sh/human/internal/findings"
)

type fakeScanRuns struct {
	last    map[string]time.Time
	base    map[string]findings.ScanBase
	readErr error
	baseErr error
	putErr  error
}

func (f *fakeScanRuns) LastScanBase(_ context.Context, _ string, scan string) (findings.ScanBase, error) {
	if f.baseErr != nil {
		return findings.ScanBase{}, f.baseErr
	}
	return f.base[scan], nil
}

func (f *fakeScanRuns) LastScanRun(_ context.Context, _ string, scan string) (time.Time, bool, error) {
	if f.readErr != nil {
		return time.Time{}, false, f.readErr
	}
	at, ok := f.last[scan]
	return at, ok, nil
}

func (f *fakeScanRuns) RecordScanRun(_ context.Context, _ string, scan string, at time.Time) error {
	if f.putErr != nil {
		return f.putErr
	}
	f.last[scan] = at
	return nil
}

type schedulerFixture struct {
	runs      *fakeScanRuns
	launched  []string
	since     []string
	running   map[string]bool
	runErr    error
	launchErr error
	schedules []config.ScanSchedule
	now       time.Time
}

func newSchedulerFixture() *schedulerFixture {
	return &schedulerFixture{
		runs:      &fakeScanRuns{last: map[string]time.Time{}, base: map[string]findings.ScanBase{}},
		running:   map[string]bool{},
		schedules: []config.ScanSchedule{{Scan: "findbugs", Every: 24 * time.Hour}},
		now:       time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC),
	}
}

func (f *schedulerFixture) deps() ScanSchedulerDeps {
	return ScanSchedulerDeps{
		Schedules: func() (string, []config.ScanSchedule, error) { return "", f.schedules, nil },
		OpenRuns:  func() (ScanRuns, func(), error) { return f.runs, func() {}, nil },
		Running: func(name string) (bool, error) {
			return f.running[name], f.runErr
		},
		Launch: func(scan, since string) error {
			if f.launchErr != nil {
				return f.launchErr
			}
			f.launched = append(f.launched, scan)
			f.since = append(f.since, since)
			return nil
		},
		Now:    func() time.Time { return f.now },
		Logger: zerolog.Nop(),
	}
}

func TestScanSchedulerPass_neverRunLaunchesAndRecords(t *testing.T) {
	f := newSchedulerFixture()
	assert.Equal(t, "findbugs", scanSchedulerPass(context.Background(), f.deps()))
	assert.Equal(t, []string{"findbugs"}, f.launched)
	assert.Equal(t, f.now, f.runs.last["findbugs"])
}

func TestScanSchedulerPass_waitsForTheInterval(t *testing.T) {
	f := newSchedulerFixture()
	f.runs.last["findbugs"] = f.now.Add(-23 * time.Hour)
	assert.Empty(t, scanSchedulerPass(context.Background(), f.deps()))
	assert.Empty(t, f.launched)

	f.runs.last["findbugs"] = f.now.Add(-24 * time.Hour)
	assert.Equal(t, "findbugs", scanSchedulerPass(context.Background(), f.deps()))
}

// A daemon that was down for three days runs the scan once, not three times:
// the run is recorded at launch, so the next pass finds it fresh.
func TestScanSchedulerPass_catchesUpOnceAfterDowntime(t *testing.T) {
	f := newSchedulerFixture()
	f.runs.last["findbugs"] = f.now.Add(-72 * time.Hour)
	scanSchedulerPass(context.Background(), f.deps())
	f.now = f.now.Add(5 * time.Minute)
	scanSchedulerPass(context.Background(), f.deps())
	assert.Equal(t, []string{"findbugs"}, f.launched)
}

// Launching tears down an agent of the same name, so a scan that is running, or
// whose liveness cannot be read, is left alone.
func TestScanSchedulerPass_neverLaunchesOverARunningScan(t *testing.T) {
	f := newSchedulerFixture()
	f.running["findbugs"] = true
	assert.Empty(t, scanSchedulerPass(context.Background(), f.deps()))

	f = newSchedulerFixture()
	f.runErr = errors.WithDetails("docker down")
	assert.Empty(t, scanSchedulerPass(context.Background(), f.deps()))
	assert.Empty(t, f.launched)
}

func TestScanSchedulerPass_failedLaunchIsNotRecorded(t *testing.T) {
	f := newSchedulerFixture()
	f.launchErr = errors.WithDetails("no container runtime")
	assert.Empty(t, scanSchedulerPass(context.Background(), f.deps()))
	_, recorded := f.runs.last["findbugs"]
	assert.False(t, recorded, "the next pass retries")
}

func TestScanSchedulerPass_oneLaunchPerPass(t *testing.T) {
	f := newSchedulerFixture()
	f.schedules = []config.ScanSchedule{{Scan: "findbugs", Every: time.Hour}, {Scan: "security", Every: time.Hour}}
	assert.Equal(t, "findbugs", scanSchedulerPass(context.Background(), f.deps()))
	assert.Equal(t, "security", scanSchedulerPass(context.Background(), f.deps()))
	assert.Equal(t, []string{"findbugs", "security"}, f.launched)
}

func TestScanSchedulerPass_quietFailures(t *testing.T) {
	ctx := context.Background()

	f := newSchedulerFixture()
	d := f.deps()
	d.Schedules = func() (string, []config.ScanSchedule, error) { return "", nil, errors.WithDetails("no project") }
	assert.Empty(t, scanSchedulerPass(ctx, d))

	f = newSchedulerFixture()
	f.schedules = nil
	assert.Empty(t, scanSchedulerPass(ctx, f.deps()))

	f = newSchedulerFixture()
	d = f.deps()
	d.OpenRuns = func() (ScanRuns, func(), error) { return nil, nil, errors.WithDetails("disk") }
	assert.Empty(t, scanSchedulerPass(ctx, d))

	f = newSchedulerFixture()
	f.runs.readErr = errors.WithDetails("locked")
	assert.Empty(t, scanSchedulerPass(ctx, f.deps()))
	assert.Empty(t, f.launched)

	f = newSchedulerFixture()
	f.schedules = []config.ScanSchedule{{Scan: "unknown", Every: time.Hour}}
	assert.Empty(t, scanSchedulerPass(ctx, f.deps()))

	// A launch whose record fails still counts as launched.
	f = newSchedulerFixture()
	f.runs.putErr = errors.WithDetails("disk full")
	assert.Equal(t, "findbugs", scanSchedulerPass(ctx, f.deps()))
}

// Every scan the config accepts must have a launcher, or the scheduler would
// accept a schedule it can never act on.
func TestScanAgentFor_coversEveryScheduledScan(t *testing.T) {
	for _, scan := range config.ScheduledScans {
		_, ok := ScanAgentFor(scan)
		assert.True(t, ok, scan)
	}
}

func TestRunScanScheduler_disabledWithoutDeps(t *testing.T) {
	done := make(chan struct{})
	go func() { RunScanScheduler(context.Background(), ScanSchedulerDeps{}); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("missing deps must disable the scheduler")
	}
}

func TestRunScanScheduler_launchesOnItsInterval(t *testing.T) {
	f := newSchedulerFixture()
	d := f.deps()
	d.Interval = time.Millisecond
	launched := make(chan string, 1)
	d.Launch = func(scan, _ string) error { launched <- scan; return nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go RunScanScheduler(ctx, d)
	select {
	case scan := <-launched:
		require.Equal(t, "findbugs", scan)
	case <-time.After(2 * time.Second):
		t.Fatal("the scheduler never launched the due scan")
	}
}

// The scheduled dependency run files its ticket and stops: the upgrades are
// that ticket's fix run.
func TestScanAgentFor_depsFilesTheTicketOnly(t *testing.T) {
	a, ok := ScanAgentFor(DepsScan)
	require.True(t, ok)
	assert.Equal(t, "/human-deps --file-ticket", a.Skill)
}

func TestScanAgentFor_gardeningFilesTicketsOnly(t *testing.T) {
	a, ok := ScanAgentFor(GardeningScan)
	require.True(t, ok)
	assert.Equal(t, "/human-gardening --file-tickets", a.Skill)
}

func TestScanStatuses(t *testing.T) {
	last := time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC)
	schedules := []config.ScanSchedule{{Scan: "deps", Every: 24 * time.Hour}, {Scan: "findbugs", Every: 12 * time.Hour}}
	runs := &fakeScanRuns{last: map[string]time.Time{"deps": last}}

	got := ScanStatuses(context.Background(), runs, "", schedules)
	assert.Equal(t, []ScanStatus{
		{Scan: "deps", Every: "daily", LastRun: "2026-12-16T06:00:00Z", NextRun: "2026-12-17T06:00:00Z"},
		{Scan: "findbugs", Every: "12h"},
	}, got)

	// Without the run record the schedules still show, without times.
	assert.Equal(t, []ScanStatus{{Scan: "deps", Every: "daily"}, {Scan: "findbugs", Every: "12h"}},
		ScanStatuses(context.Background(), nil, "", schedules))
	assert.Equal(t, []ScanStatus{{Scan: "deps", Every: "daily"}, {Scan: "findbugs", Every: "12h"}},
		ScanStatuses(context.Background(), &fakeScanRuns{readErr: assert.AnError}, "", schedules))
}

const (
	shaA = "0123456789abcdef0123456789abcdef01234567"
	shaB = "89abcdef0123456789abcdef0123456789abcdef"
)

// A scoped run is only as good as its base, so every doubt about the base ends
// in a full sweep: no full: line, no recorded commit, no recorded full sweep,
// a full sweep that is due, or a commit that is not an object name.
func TestScanSince(t *testing.T) {
	at := time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	scoped := config.ScanSchedule{Scan: "findbugs", Every: 24 * time.Hour, Full: 7 * 24 * time.Hour}
	fresh := findings.ScanBase{Commit: shaA, FullAt: at.Add(-48 * time.Hour)}

	assert.Equal(t, shaA, ScanSince(scoped, fresh, at))
	for name, c := range map[string]struct {
		s    config.ScanSchedule
		base findings.ScanBase
	}{
		"no full: line":      {config.ScanSchedule{Scan: "findbugs", Every: 24 * time.Hour}, fresh},
		"no commit":          {scoped, findings.ScanBase{FullAt: fresh.FullAt}},
		"no full sweep":      {scoped, findings.ScanBase{Commit: shaA}},
		"full sweep due":     {scoped, findings.ScanBase{Commit: shaA, FullAt: at.Add(-7 * 24 * time.Hour)}},
		"not an object name": {scoped, findings.ScanBase{Commit: "HEAD~1; rm -rf /", FullAt: fresh.FullAt}},
		"abbreviated sha":    {scoped, findings.ScanBase{Commit: "0123456", FullAt: fresh.FullAt}},
		"uppercase hex":      {scoped, findings.ScanBase{Commit: strings.ToUpper(shaA), FullAt: fresh.FullAt}},
	} {
		assert.Empty(t, ScanSince(c.s, c.base, at), name)
	}
	assert.True(t, IsCommitSHA(shaA+"0123456789abcdef01234567"), "a sha256 object name is a commit too")
}

func TestScanSchedulerPass_scopedRunPassesItsBase(t *testing.T) {
	f := newSchedulerFixture()
	f.schedules = []config.ScanSchedule{{Scan: "findbugs", Every: 24 * time.Hour, Full: 7 * 24 * time.Hour}}
	f.runs.last["findbugs"] = f.now.Add(-24 * time.Hour)
	f.runs.base["findbugs"] = findings.ScanBase{Commit: shaB, FullAt: f.now.Add(-24 * time.Hour)}
	scanSchedulerPass(context.Background(), f.deps())
	assert.Equal(t, []string{shaB}, f.since)
}

func TestScanSchedulerPass_unreadableBaseSweepsEverything(t *testing.T) {
	f := newSchedulerFixture()
	f.schedules = []config.ScanSchedule{{Scan: "findbugs", Every: 24 * time.Hour, Full: 7 * 24 * time.Hour}}
	f.runs.baseErr = assert.AnError
	assert.Equal(t, "findbugs", scanSchedulerPass(context.Background(), f.deps()))
	assert.Equal(t, []string{""}, f.since)
}
