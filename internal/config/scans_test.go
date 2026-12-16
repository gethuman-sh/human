package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func scanDoc(t *testing.T, yaml string) *Document {
	t.Helper()
	doc, err := Parse([]byte(yaml), ".humanconfig.yaml")
	require.NoError(t, err)
	return doc
}

func scanProblems(doc *Document) []Problem {
	var out []Problem
	for _, p := range doc.Validate() {
		if p.Rule == "scan-schedule" {
			out = append(out, p)
		}
	}
	return out
}

func TestScanSchedules_absentSectionSchedulesNothing(t *testing.T) {
	doc := scanDoc(t, "trackers: []\n")
	assert.Empty(t, doc.ScanSchedules())
	assert.Empty(t, scanProblems(doc))
}

func TestScanSchedules_validEntries(t *testing.T) {
	for raw, want := range map[string]time.Duration{
		"daily":  24 * time.Hour,
		"Weekly": 7 * 24 * time.Hour,
		"12h":    12 * time.Hour,
		"1h":     time.Hour,
	} {
		doc := scanDoc(t, "scans:\n  findbugs:\n    every: "+raw+"\n")
		assert.Equal(t, []ScanSchedule{{Scan: "findbugs", Every: want, Full: max(DefaultFullSweep, want)}}, doc.ScanSchedules(), raw)
		assert.Empty(t, scanProblems(doc), raw)
	}
}

// Each broken entry is reported with a fix and left out of the schedule, so the
// daemon never runs a scan on a schedule nobody wrote.
func TestScanSchedules_brokenEntriesAreErrorsAndNotScheduled(t *testing.T) {
	for name, yaml := range map[string]string{
		"not schedulable":   "scans:\n  brainstorm:\n    every: daily\n",
		"no every":          "scans:\n  findbugs:\n    at: night\n",
		"scalar entry":      "scans:\n  findbugs: daily\n",
		"not an interval":   "scans:\n  findbugs:\n    every: often\n",
		"below the minimum": "scans:\n  findbugs:\n    every: 5m\n",
		"not a mapping":     "scans:\n  - findbugs\n",
	} {
		doc := scanDoc(t, yaml)
		assert.Empty(t, doc.ScanSchedules(), name)
		problems := scanProblems(doc)
		require.Len(t, problems, 1, name)
		assert.Equal(t, Error, problems[0].Severity, name)
		assert.NotEmpty(t, problems[0].Fix, name)
	}
}

func TestScanSchedules_fullSweepInterval(t *testing.T) {
	doc := scanDoc(t, "scans:\n  security:\n    every: daily\n    full: weekly\n  findbugs:\n    every: 12h\n    full: 12h\n")
	assert.Equal(t, []ScanSchedule{
		{Scan: "findbugs", Every: 12 * time.Hour, Full: 12 * time.Hour},
		{Scan: "security", Every: 24 * time.Hour, Full: 7 * 24 * time.Hour},
	}, doc.ScanSchedules())
	assert.Empty(t, scanProblems(doc))
}

// Left out, full: scopes findbugs and security with a weekly full sweep, and
// leaves the scans that cannot be scoped sweeping everything every run.
func TestScanSchedules_defaultFullSweep(t *testing.T) {
	doc := scanDoc(t, "scans:\n  findbugs:\n    every: daily\n  security:\n    every: 336h\n  gardening:\n    every: daily\n  deps:\n    every: daily\n")
	assert.Equal(t, []ScanSchedule{
		{Scan: "deps", Every: 24 * time.Hour},
		{Scan: "findbugs", Every: 24 * time.Hour, Full: DefaultFullSweep},
		{Scan: "gardening", Every: 24 * time.Hour},
		{Scan: "security", Every: 336 * time.Hour, Full: 336 * time.Hour},
	}, doc.ScanSchedules())
}

// A full: the scan cannot keep is refused with a fix, never quietly read as
// "sweep everything every time".
func TestScanSchedules_brokenFullIntervalIsAnError(t *testing.T) {
	for name, yaml := range map[string]string{
		"scan cannot be scoped": "scans:\n  gardening:\n    every: daily\n    full: weekly\n",
		"not an interval":       "scans:\n  findbugs:\n    every: daily\n    full: sometimes\n",
		"shorter than every":    "scans:\n  findbugs:\n    every: daily\n    full: 12h\n",
	} {
		doc := scanDoc(t, yaml)
		assert.Empty(t, doc.ScanSchedules(), name)
		problems := scanProblems(doc)
		require.Len(t, problems, 1, name)
		assert.Contains(t, problems[0].Message, ".full:", name)
		assert.NotEmpty(t, problems[0].Fix, name)
	}
}

func TestScanSchedules_goodEntrySurvivesABadNeighbour(t *testing.T) {
	doc := scanDoc(t, "scans:\n  brainstorm:\n    every: daily\n  findbugs:\n    every: 24h\n")
	assert.Equal(t, []ScanSchedule{{Scan: "findbugs", Every: 24 * time.Hour, Full: DefaultFullSweep}}, doc.ScanSchedules())
	problems := scanProblems(doc)
	require.Len(t, problems, 1)
	assert.Equal(t, "brainstorm", problems[0].Instance)
}

func TestFormatScanInterval_readsBackAsWritten(t *testing.T) {
	for in, want := range map[time.Duration]string{
		24 * time.Hour:     "daily",
		7 * 24 * time.Hour: "weekly",
		12 * time.Hour:     "12h",
		90 * time.Minute:   "1h30m",
		45 * time.Second:   "45s",
	} {
		assert.Equal(t, want, FormatScanInterval(in))
		back, err := ParseScanInterval(want)
		require.NoError(t, err)
		assert.Equal(t, in, back)
	}
}
