// Package findings remembers which tickets a scheduled scan has already filed,
// so a scan that runs every day files each finding once.
//
// The identity of a finding is defined by the scan's prompt, not here: a bug
// scan names the file, the enclosing symbol and the category; a dependency scan
// names the manager and the package. This package only normalises that string,
// hashes it, and decides what a repeat sighting means, so the same machinery
// serves every scan and every language.
package findings

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"github.com/gethuman-sh/human/errors"
)

// scanPattern is the grammar of a scan name. It is stored and shown in markers,
// so it stays a plain token rather than free text.
var scanPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// ValidateScan rejects a scan name that is not a plain lower-case token.
func ValidateScan(scan string) error {
	if !scanPattern.MatchString(scan) {
		return errors.WithDetails("scan must be a lower-case name such as findbugs or deps", "scan", scan)
	}
	return nil
}

// Fingerprint turns a scan's identity string into the stable key the ledger
// stores. Case and runs of whitespace are folded because the identity is
// written by an agent, and two runs that differ only in how they spaced or
// capitalised the same symbol must still match.
func Fingerprint(identity string) (string, error) {
	norm := strings.Join(strings.Fields(strings.ToLower(identity)), " ")
	if norm == "" {
		return "", errors.WithDetails("finding identity must not be empty")
	}
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:8]), nil
}

// Prior is what became of the ticket an earlier run filed for the same finding.
type Prior int

const (
	// PriorNone means no earlier run filed this finding.
	PriorNone Prior = iota
	// PriorOpen means the earlier ticket is still open: the work is already
	// on the board, and a second ticket would only split it.
	PriorOpen
	// PriorFixed means the earlier ticket was closed after its fix shipped.
	// The finding coming back is a regression, which is worth a new ticket.
	PriorFixed
	// PriorDeclined means the earlier ticket was closed without a shipped fix:
	// a person or the pipeline judged it not worth fixing, and filing it again
	// every day would overrule that judgement by attrition.
	PriorDeclined
)

// Action is what to do with a finding a scan reports.
type Action int

const (
	// File creates a new ticket.
	File Action = iota
	// FileRegression creates a new ticket that names the earlier, fixed one.
	FileRegression
	// SkipOpen files nothing because the earlier ticket is still open.
	SkipOpen
	// SkipDeclined files nothing because the earlier ticket was declined.
	SkipDeclined
)

// DecideRecurring maps a prior to an action for a finding that recurs by
// design, such as the dependency run's single ticket: one ticket at a time, and
// once it is closed, however it was closed, the next run files a fresh one.
func DecideRecurring(prior Prior) Action {
	if prior == PriorOpen {
		return SkipOpen
	}
	return File
}

// Decide maps what became of the earlier ticket to what the scan does now.
func Decide(prior Prior) Action {
	switch prior {
	case PriorOpen:
		return SkipOpen
	case PriorFixed:
		return FileRegression
	case PriorDeclined:
		return SkipDeclined
	default:
		return File
	}
}
