package daemon

import (
	"context"
	"time"

	"github.com/rs/zerolog"

	"github.com/gethuman-sh/human/internal/config"
)

// ScanSchedulerInterval is how often the scheduler checks whether a scan is
// due. Schedules are hours apart, so a few minutes of lateness costs nothing,
// and one launch per pass spreads scans that fall due together.
var ScanSchedulerInterval = 5 * time.Minute

// ScanAgent is how a scan is launched: the agent name it runs under, which is
// also what tells a running scan apart, and the skill it runs.
type ScanAgent struct {
	Name  string
	Skill string
}

// scanAgents covers every scan the daemon can launch, from the board's buttons
// or on a schedule. config.ScheduledScans must be a subset of it.
var scanAgents = map[string]ScanAgent{
	"findbugs": {Name: "findbugs", Skill: "/human-findbugs"},
	"security": {Name: "findsecurity", Skill: "/human-security"},
	// The scheduled dependency run only files its one ticket; the upgrades are
	// that ticket's fix run, so they go through review and the PR like any fix.
	DepsScan: {Name: "findupgrades", Skill: "/human-deps --file-ticket"},
	// Each gardening finding is its own ticket, fixed by /human-refactor
	// behind a behaviour-preservation proof.
	GardeningScan: {Name: "gardening", Skill: "/human-gardening --file-tickets"},
}

// GardeningScan is the gardening run's scan name. Its tickets are fixed by
// the refactoring pipeline, not by autofix.
const GardeningScan = "gardening"

// DepsScan is the dependency run's scan name. Its ticket is fixed by the
// dependency pipeline, not by autofix.
const DepsScan = "deps"

// ScanAgentFor returns how to launch a scan.
func ScanAgentFor(scan string) (ScanAgent, bool) {
	a, ok := scanAgents[scan]
	return a, ok
}

// ScanRuns records when each scan last started.
type ScanRuns interface {
	LastScanRun(ctx context.Context, project, scan string) (time.Time, bool, error)
	RecordScanRun(ctx context.Context, project, scan string, at time.Time) error
}

// ScanStatuses reports each schedule with its last start and when it is next
// due, in schedule order. A scan that never ran is due now and has no NextRun.
// With no run record (runs nil, or a read that fails) the schedules still show,
// without times: the board can say what is scheduled even when it cannot say
// when it last ran.
func ScanStatuses(ctx context.Context, runs ScanRuns, project string, schedules []config.ScanSchedule) []ScanStatus {
	out := make([]ScanStatus, 0, len(schedules))
	for _, s := range schedules {
		st := ScanStatus{Scan: s.Scan, Every: config.FormatScanInterval(s.Every)}
		if runs != nil {
			if last, ok, err := runs.LastScanRun(ctx, project, s.Scan); err == nil && ok {
				st.LastRun = last.UTC().Format(time.RFC3339)
				st.NextRun = last.Add(s.Every).UTC().Format(time.RFC3339)
			}
		}
		out = append(out, st)
	}
	return out
}

// ScanSchedulerDeps are the scheduler's collaborators.
type ScanSchedulerDeps struct {
	// Schedules reads the project's scans: section and the namespace its runs
	// are recorded under. It is called every pass, so an edit to .humanconfig
	// takes effect without a daemon restart.
	Schedules func() (project string, schedules []config.ScanSchedule, err error)
	// OpenRuns opens the run record for one pass.
	OpenRuns func() (ScanRuns, func(), error)
	// Running reports whether the scan's agent is alive. Launching tears down
	// an existing agent of the same name, so an unknown answer means "do not
	// launch" rather than "probably not running".
	Running  func(agentName string) (bool, error)
	Launch   func(scan string) error
	Now      func() time.Time
	Interval time.Duration
	Logger   zerolog.Logger
}

// RunScanScheduler launches each scheduled scan when its interval has passed
// since it last started. The first pass waits one interval, so a daemon
// restart is not also a burst of scans. Missing deps disable it.
func RunScanScheduler(ctx context.Context, deps ScanSchedulerDeps) {
	if deps.Schedules == nil || deps.OpenRuns == nil || deps.Running == nil || deps.Launch == nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(JitteredInterval(deps.Interval, BoardReconcileJitter)):
			scanSchedulerPass(ctx, deps)
		}
	}
}

// scanSchedulerPass launches at most one due scan and returns its name.
func scanSchedulerPass(ctx context.Context, deps ScanSchedulerDeps) string {
	project, schedules, err := deps.Schedules()
	if err != nil {
		deps.Logger.Debug().Err(err).Msg("scan scheduler: no schedules this pass")
		return ""
	}
	if len(schedules) == 0 {
		return ""
	}
	runs, closeRuns, err := deps.OpenRuns()
	if err != nil {
		deps.Logger.Warn().Err(err).Msg("scan scheduler: cannot open the scan run record")
		return ""
	}
	defer closeRuns()

	now := time.Now
	if deps.Now != nil {
		now = deps.Now
	}
	at := now()
	for _, s := range schedules {
		if launchIfDue(ctx, deps, runs, project, s, at) {
			return s.Scan
		}
	}
	return ""
}

func launchIfDue(ctx context.Context, deps ScanSchedulerDeps, runs ScanRuns, project string, s config.ScanSchedule, at time.Time) bool {
	log := deps.Logger.With().Str("scan", s.Scan).Logger()
	agent, ok := ScanAgentFor(s.Scan)
	if !ok {
		log.Warn().Msg("scan scheduler: no launcher for this scan")
		return false
	}
	last, ran, err := runs.LastScanRun(ctx, project, s.Scan)
	if err != nil {
		log.Warn().Err(err).Msg("scan scheduler: cannot read the last run")
		return false
	}
	if ran && at.Sub(last) < s.Every {
		return false
	}
	running, err := deps.Running(agent.Name)
	if err != nil {
		log.Warn().Err(err).Msg("scan scheduler: cannot tell whether the scan is running")
		return false
	}
	if running {
		return false
	}
	if err := deps.Launch(s.Scan); err != nil {
		log.Warn().Err(err).Msg("scan scheduler: launch failed; retrying next pass")
		return false
	}
	if err := runs.RecordScanRun(ctx, project, s.Scan, at); err != nil {
		log.Warn().Err(err).Msg("scan scheduler: launched, but could not record the run")
	}
	log.Info().Dur("every", s.Every).Msg("scan scheduler: launched scheduled scan")
	return true
}
