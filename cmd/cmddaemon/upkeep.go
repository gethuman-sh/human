package cmddaemon

import (
	"context"

	"github.com/gethuman-sh/human/errors"
	"github.com/gethuman-sh/human/internal/daemon"
	"github.com/gethuman-sh/human/internal/findings"
	"github.com/gethuman-sh/human/internal/tracker"
	"github.com/gethuman-sh/human/internal/vault"
)

// upkeepLogLimit is how many of the newest log entries the board carries.
const upkeepLogLimit = 50

// sharedUpkeepLog writes the upkeep log through the shared findings store, so
// a store that could not be opened at start is retried on the next tick.
type sharedUpkeepLog struct{}

func (sharedUpkeepLog) AppendUpkeep(ctx context.Context, e findings.UpkeepEntry) error {
	ledger := sharedFindingsLedger()
	if ledger == nil {
		return errors.WithDetails("findings store unavailable", "path", findings.DefaultDBPath())
	}
	return ledger.AppendUpkeep(ctx, e)
}

func (sharedUpkeepLog) UnclosedFindings(ctx context.Context) ([]findings.Record, error) {
	ledger := sharedFindingsLedger()
	if ledger == nil {
		return nil, errors.WithDetails("findings store unavailable", "path", findings.DefaultDBPath())
	}
	return ledger.UnclosedFindings(ctx)
}

// upkeepTicketReader reads a scan-filed ticket that left the board from the PM
// tracker of the project it belongs to.
func upkeepTicketReader(reg *daemon.ProjectRegistry, resolver *vault.Resolver) daemon.UpkeepTicketReader {
	return func(ctx context.Context, key string) (daemon.UpkeepTicket, error) {
		entry, err := reg.EntryForKey(key)
		if err != nil {
			return daemon.UpkeepTicket{}, err
		}
		provider, _, err := resolvePMProvider(entry.Dir, entry.EnvLookup(), resolver)
		if err != nil {
			return daemon.UpkeepTicket{}, err
		}
		issue, err := provider.GetIssue(ctx, key)
		if err != nil {
			return daemon.UpkeepTicket{}, err
		}
		comments, err := provider.ListComments(ctx, key)
		if err != nil {
			return daemon.UpkeepTicket{}, err
		}
		return daemon.UpkeepTicket{
			Closed:   issue.StatusType == tracker.CategoryDone || issue.StatusType == tracker.CategoryClosed,
			Title:    issue.Title,
			Comments: comments,
		}, nil
	}
}

// upkeepProjectOf resolves the ledger namespace of a ticket's project.
func upkeepProjectOf(reg *daemon.ProjectRegistry) func(string) string {
	return func(key string) string {
		entry, err := reg.EntryForKey(key)
		if err != nil {
			return ""
		}
		return ledgerProject(reg, entry)
	}
}

// boardUpkeep is the sole project's upkeep log and records for the Bugs pane.
// Nil when the project or the store cannot be read: the pane then shows no
// log rather than an empty one that would read as "nothing was done".
func boardUpkeep(ctx context.Context, reg *daemon.ProjectRegistry) *daemon.UpkeepView {
	entry, err := reg.SoleEntry()
	if err != nil {
		return nil
	}
	ledger := sharedFindingsLedger()
	if ledger == nil {
		return nil
	}
	project := ledgerProject(reg, entry)
	tickets, err := ledger.TicketUpkeep(ctx, project)
	if err != nil {
		return nil
	}
	recent, err := ledger.RecentUpkeep(ctx, project, upkeepLogLimit)
	if err != nil {
		return nil
	}
	return daemon.UpkeepViewOf(tickets, recent)
}
