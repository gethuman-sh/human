package daemon

import (
	"encoding/json"
	"net"
	"strings"

	"github.com/gethuman-sh/human/errors"
	"github.com/gethuman-sh/human/internal/findings"
)

// BugCreateRequest is the bug-create wire payload: the Bugs pane's + dialog —
// a title and a free-text description. A scan filing a finding also names the
// scan and the finding's identity, so a repeat run files nothing new.
type BugCreateRequest struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Scan        string `json:"scan,omitempty"`
	Finding     string `json:"finding,omitempty"`
	Recurring   bool   `json:"recurring,omitempty"`
	Area        string `json:"area,omitempty"`
}

// BugCreateResponse reports the created bug ticket. When Skipped is set nothing
// was filed and Key names the earlier ticket that already carries the finding.
type BugCreateResponse struct {
	Key          string `json:"key"`
	URL          string `json:"url,omitempty"`
	Skipped      string `json:"skipped,omitempty"`
	RegressionOf string `json:"regression_of,omitempty"`
}

// AsFinding is the request as a scan finding, for FileFinding.
func (r BugCreateRequest) AsFinding() FindingRequest {
	return FindingRequest(r)
}

// ValidateBugCreate rejects a request no tracker could accept. Trimming lives
// here so every transport (route, client, tests) agrees on what "empty" means.
func ValidateBugCreate(req BugCreateRequest) error {
	if strings.TrimSpace(req.Title) == "" {
		return errors.WithDetails("bug title must not be empty")
	}
	return validateFindingOrigin(req.Scan, req.Finding, req.Recurring, req.Area)
}

// validateFindingOrigin requires the scan and the finding identity together:
// an identity without a scan has no namespace, and a scan without an identity
// has nothing to deduplicate on.
func validateFindingOrigin(scan, finding string, recurring bool, area string) error {
	if scan == "" && finding == "" {
		if recurring || area != "" {
			return errors.WithDetails("a recurring finding, or one naming its area, needs the scan name and the finding identity")
		}
		return nil
	}
	if scan == "" || strings.TrimSpace(finding) == "" {
		return errors.WithDetails("a scan finding needs both the scan name and the finding identity", "scan", scan)
	}
	if err := findings.ValidateScan(scan); err != nil {
		return err
	}
	return findings.ValidateArea(scan, area)
}

// handleBugCreate files a defect ticket on the PM tracker. One JSON arg,
// mirroring idea-create, so free-text titles and descriptions survive arg
// splitting.
func (s *Server) handleBugCreate(conn net.Conn, args []string) {
	if s.BugCreator == nil {
		s.writeError(conn, "bug creation not available", 1)
		return
	}
	if len(args) != 1 {
		s.writeError(conn, "bug-create requires one JSON arg", 1)
		return
	}
	var req BugCreateRequest
	if err := json.Unmarshal([]byte(args[0]), &req); err != nil {
		s.writeError(conn, "invalid bug-create request: "+err.Error(), 1)
		return
	}
	if err := ValidateBugCreate(req); err != nil {
		s.writeError(conn, err.Error(), 1)
		return
	}
	created, err := s.BugCreator(req)
	if err != nil {
		s.writeError(conn, err.Error(), 1)
		return
	}
	s.pokeBoard()
	data, err := json.Marshal(created)
	if err != nil {
		s.writeError(conn, err.Error(), 1)
		return
	}
	resp := Response{Stdout: string(data) + "\n"}
	enc := json.NewEncoder(conn)
	_ = enc.Encode(resp)
}
