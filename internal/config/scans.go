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
type ScanSchedule struct {
	Scan  string
	Every time.Duration
}

// ScheduledScans are the scans the daemon can run unattended today. A scan
// joins this list only once what it finds ends up as tickets the pipeline can
// fix; scheduling one that only writes a report would spend a fleet of agents
// on a file nobody reads.
var ScheduledScans = []string{"deps", "findbugs", "gardening", "security"}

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
	return ScanSchedule{Scan: name, Every: every}, nil
}

func isScheduledScan(name string) bool {
	for _, s := range ScheduledScans {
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
