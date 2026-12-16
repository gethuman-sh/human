package config

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ScanSchedule is one entry of the scans: section: a scan the daemon runs on
// its own, and how long it waits between runs.
//
//	scans:
//	  findbugs:
//	    every: daily
//	    full: weekly
type ScanSchedule struct {
	Scan  string
	Every time.Duration
	// Full is how often a run sweeps the whole codebase. Zero means every run
	// does, which is what a scan outside ScopedScans always does. Between full
	// sweeps a run looks only at what changed since the last run started.
	Full time.Duration
}

// ScheduledScans are the scans the daemon can run unattended today. A scan
// joins this list only once what it finds ends up as tickets the pipeline can
// fix; scheduling one that only writes a report would spend a fleet of agents
// on a file nobody reads.
var ScheduledScans = []string{"deps", "findbugs", "gardening", "security"}

// ScopedScans are the scheduled scans that can limit a run to the code changed
// since the last one. A bug or a vulnerability sits in a line someone wrote,
// so a run over the changes finds the new ones; the dependency run reads
// manifests and the registry, and gardening judges the shape of the whole
// codebase, so neither has a smaller unit to look at.
var ScopedScans = []string{"findbugs", "security"}

// DefaultFullSweep is how often a scoped scan sweeps everything when full: is
// left out. A week bounds how long a change a crashed scoped run never read,
// or code a scoped run had no reason to look at, can go unscanned.
const DefaultFullSweep = 7 * 24 * time.Hour

// MinScanInterval bounds how often a scan may run. Every run launches a fleet
// of agents, so a typo such as "1m" for "1h" must fail loudly instead of
// spending a day's budget in an hour.
const MinScanInterval = time.Hour

const scansSection = "scans"

// ParseScanInterval reads an every: value: "daily", "weekly", or a Go duration
// such as "12h".
func ParseScanInterval(value string) (time.Duration, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "daily":
		return 24 * time.Hour, nil
	case "weekly":
		return 7 * 24 * time.Hour, nil
	}
	return time.ParseDuration(strings.TrimSpace(value))
}

// FormatScanInterval spells an interval the way ParseScanInterval reads it,
// so the board shows what the person wrote in .humanconfig.
func FormatScanInterval(d time.Duration) string {
	switch d {
	case 24 * time.Hour:
		return "daily"
	case 7 * 24 * time.Hour:
		return "weekly"
	}
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

// ScanSchedules returns the valid entries of the scans: section, sorted by
// scan name. Invalid entries are left out here and reported by Validate, so
// the scheduler never runs a scan on a schedule the person did not write.
func (d *Document) ScanSchedules() []ScanSchedule {
	schedules, _ := d.scanSchedules()
	return schedules
}

func (d *Document) scanSchedules() ([]ScanSchedule, []Problem) {
	section := mapValue(d.mapping(), scansSection)
	if section == nil {
		return nil, nil
	}
	if section.Kind != yaml.MappingNode {
		return nil, []Problem{scanProblem("", "scans: must map each scan name to its schedule",
			"write it as\n  scans:\n    findbugs:\n      every: daily")}
	}
	var schedules []ScanSchedule
	var problems []Problem
	for i := 0; i+1 < len(section.Content); i += 2 {
		name := section.Content[i].Value
		schedule, problem := parseScanEntry(name, section.Content[i+1])
		if problem != nil {
			problems = append(problems, *problem)
			continue
		}
		schedules = append(schedules, schedule)
	}
	sort.Slice(schedules, func(a, b int) bool { return schedules[a].Scan < schedules[b].Scan })
	return schedules, problems
}

func parseScanEntry(name string, entry *yaml.Node) (ScanSchedule, *Problem) {
	if !isScheduledScan(name) {
		p := scanProblem(name, fmt.Sprintf("scans.%s: %q cannot run on a schedule", name, name),
			"use one of: "+strings.Join(ScheduledScans, ", "))
		return ScanSchedule{}, &p
	}
	if entry.Kind != yaml.MappingNode || scalarAt(entry, "every") == "" {
		p := scanProblem(name, fmt.Sprintf("scans.%s has no every: value, so it would never run", name),
			"add every: daily (or weekly, or a duration such as 12h)")
		return ScanSchedule{}, &p
	}
	raw := scalarAt(entry, "every")
	every, err := ParseScanInterval(raw)
	if err != nil {
		p := scanProblem(name, fmt.Sprintf("scans.%s.every: %q is not an interval", name, raw),
			"use daily, weekly, or a duration such as 12h")
		return ScanSchedule{}, &p
	}
	if every < MinScanInterval {
		p := scanProblem(name, fmt.Sprintf("scans.%s.every: %s is shorter than the minimum of %s; each run launches a fleet of agents", name, raw, MinScanInterval),
			"use 1h or longer")
		return ScanSchedule{}, &p
	}
	full, problem := parseFullInterval(name, entry, every)
	if problem != nil {
		return ScanSchedule{}, problem
	}
	return ScanSchedule{Scan: name, Every: every, Full: full}, nil
}

// parseFullInterval reads the optional full: value. A full sweep more often
// than the runs themselves could never happen, so it is refused rather than
// read as "every run is full", which leaving full: out already says.
func parseFullInterval(name string, entry *yaml.Node, every time.Duration) (time.Duration, *Problem) {
	raw := scalarAt(entry, "full")
	if raw == "" {
		return defaultFullSweep(name, every), nil
	}
	if !contains(ScopedScans, name) {
		p := scanProblem(name, fmt.Sprintf("scans.%s.full: every %s run already sweeps the whole codebase", name, name),
			"remove full:, or use it with one of: "+strings.Join(ScopedScans, ", "))
		return 0, &p
	}
	full, err := ParseScanInterval(raw)
	if err != nil {
		p := scanProblem(name, fmt.Sprintf("scans.%s.full: %q is not an interval", name, raw),
			"use daily, weekly, or a duration such as 72h")
		return 0, &p
	}
	if full < every {
		p := scanProblem(name, fmt.Sprintf("scans.%s.full: %s is shorter than every: %s, so it could never be kept", name, raw, scalarAt(entry, "every")),
			"make full: at least as long as every:, or remove it to sweep everything on every run")
		return 0, &p
	}
	return full, nil
}

// defaultFullSweep scopes a scan that can be scoped, with a full sweep a week
// apart, or on every run when the runs themselves are a week or more apart.
func defaultFullSweep(name string, every time.Duration) time.Duration {
	if !contains(ScopedScans, name) {
		return 0
	}
	return max(DefaultFullSweep, every)
}

func isScheduledScan(name string) bool {
	return contains(ScheduledScans, name)
}

func contains(list []string, name string) bool {
	for _, s := range list {
		if s == name {
			return true
		}
	}
	return false
}

func scanProblem(instance, message, fix string) Problem {
	return Problem{Severity: Error, Rule: "scan-schedule", Section: scansSection, Instance: instance, Message: message, Fix: fix}
}

func scanScheduleProblems(d *Document) []Problem {
	_, problems := d.scanSchedules()
	return problems
}
