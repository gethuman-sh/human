package agent

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gethuman-sh/human/errors"
	"github.com/gethuman-sh/human/internal/claude/hookevents"
	"github.com/gethuman-sh/human/internal/devcontainer"
	"github.com/gethuman-sh/human/internal/gitrepo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withTempLogs redirects the execution-log root at the package-level override,
// the same way the stream and regression tests do.
func withTempLogs(t *testing.T) {
	t.Helper()
	agentLogsDirOverride = t.TempDir()
	t.Cleanup(func() { agentLogsDirOverride = "" })
}

// stderrFrame wraps payload in a Docker stdcopy multiplexed stderr frame.
func stderrFrame(payload string) []byte {
	h := make([]byte, 8)
	h[0] = 2 // stderr stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(payload)))
	return append(h, []byte(payload)...)
}

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }
func nopCloser() io.Closer           { return io.NopCloser(strings.NewReader("")) }
func contains(s, sub string) bool    { return strings.Contains(s, sub) }

func withLogRoot(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	agentLogsDirOverride = tmp
	t.Cleanup(func() { agentLogsDirOverride = "" })
	return tmp
}

func TestExecClaudeDetached_WritesLaunchRecord(t *testing.T) {
	withLogRoot(t)
	mgr := &Manager{Docker: &mockDockerClient{}}
	// The tee goroutine creates output.log asynchronously; without this wait
	// it races the TempDir RemoveAll and cleanup fails with ENOTEMPTY.
	t.Cleanup(mgr.teeWG.Wait)
	exe, err := mgr.execClaudeDetached(context.Background(), "cid", "vscode", "", "", StartOpts{
		Name: "a", Prompt: "P", Model: "opus",
	})
	if err != nil {
		t.Fatalf("execClaudeDetached: %v", err)
	}
	if exe == nil {
		t.Fatal("expected non-nil execution")
	}
	if !containsArg(exe.Launch.Argv, "-p") || !containsArg(exe.Launch.Argv, "P") {
		t.Fatalf("argv missing -p/P: %v", exe.Launch.Argv)
	}
	if !containsArg(exe.Launch.Argv, "--model") || !containsArg(exe.Launch.Argv, "opus") {
		t.Fatalf("argv missing --model/opus: %v", exe.Launch.Argv)
	}
	if exe.Launch.ContainerID != "cid" {
		t.Fatalf("container_id = %q, want cid", exe.Launch.ContainerID)
	}
}

// A run in a worktree records the commit it started on, read from the
// worktree itself; a run without one records none.
func TestExecClaudeDetached_RecordsStartCommit(t *testing.T) {
	withLogRoot(t)
	prev := gitrepo.RevParse
	var asked string
	gitrepo.RevParse = func(_ context.Context, dir, rev string) (string, error) {
		asked = dir + "@" + rev
		return "0123456789abcdef0123456789abcdef01234567", nil
	}
	t.Cleanup(func() { gitrepo.RevParse = prev })
	mgr := &Manager{Docker: &mockDockerClient{}}
	t.Cleanup(mgr.teeWG.Wait)

	exe, err := mgr.execClaudeDetached(context.Background(), "cid", "vscode", "/wt/run", "/repo", StartOpts{Name: "a", Prompt: "P"})
	if err != nil {
		t.Fatalf("execClaudeDetached: %v", err)
	}
	if asked != "/wt/run@HEAD" {
		t.Fatalf("read %q, want the worktree's HEAD", asked)
	}
	if exe.Launch.StartCommit != "0123456789abcdef0123456789abcdef01234567" {
		t.Fatalf("start_commit = %q", exe.Launch.StartCommit)
	}

	asked = ""
	exe, err = mgr.execClaudeDetached(context.Background(), "cid", "vscode", "", "", StartOpts{Name: "b", Prompt: "P"})
	if err != nil {
		t.Fatalf("execClaudeDetached: %v", err)
	}
	if asked != "" || exe.Launch.StartCommit != "" {
		t.Fatalf("a run outside a worktree read %q and recorded %q", asked, exe.Launch.StartCommit)
	}
}

// teeMock emits a stdout and a stderr frame so the tee demux can be observed.
type teeMock struct {
	mockDockerClient
}

func (m *teeMock) ExecAttach(_ context.Context, _ string) (devcontainer.ExecAttachResponse, error) {
	frames := append(stdoutFrame("OUT"), stderrFrame("ERR")...)
	return devcontainer.ExecAttachResponse{
		Reader: bytesReader(frames),
		Conn:   nopCloser(),
	}, nil
}

func TestTeeExecOutput_DemuxesStdoutAndStderr(t *testing.T) {
	withLogRoot(t)
	mgr := &Manager{Docker: &teeMock{}}
	exe, err := mgr.execClaudeDetached(context.Background(), "cid", "vscode", "", "", StartOpts{Name: "tee", Prompt: "p"})
	if err != nil {
		t.Fatalf("execClaudeDetached: %v", err)
	}
	if exe == nil {
		t.Fatal("expected non-nil execution")
	}
	// The tee goroutine has flushed and closed the log once the WaitGroup
	// releases, so a single read observes the complete demuxed output.
	mgr.teeWG.Wait()
	data, _ := os.ReadFile(filepath.Join(exe.Dir(), "output.log"))
	out := string(data)
	if !contains(out, "OUT") || !contains(out, "ERR") {
		t.Fatalf("output.log missing demuxed payloads, got %q", out)
	}
}

// inspectTeeMock reports the exec as exited with a nonzero code so the tee's
// exit trailer can be observed.
type inspectTeeMock struct {
	teeMock
}

func (m *inspectTeeMock) ExecInspect(_ context.Context, _ string) (devcontainer.ExecInspectResponse, error) {
	return devcontainer.ExecInspectResponse{ExitCode: 137, Running: false}, nil
}

func TestTeeExecOutput_AppendsExitCodeTrailer(t *testing.T) {
	withLogRoot(t)
	mgr := &Manager{Docker: &inspectTeeMock{}}
	exe, err := mgr.execClaudeDetached(context.Background(), "cid", "vscode", "", "", StartOpts{Name: "tee", Prompt: "p"})
	if err != nil {
		t.Fatalf("execClaudeDetached: %v", err)
	}
	if exe == nil {
		t.Fatal("expected non-nil execution")
	}
	mgr.teeWG.Wait()
	data, _ := os.ReadFile(filepath.Join(exe.Dir(), "output.log"))
	if !strings.HasSuffix(strings.TrimRight(string(data), "\n"), "[human] claude exec exited with code 137") {
		t.Fatalf("output.log missing exit trailer, got %q", string(data))
	}
}

// inspectErrTeeMock fails inspection so the trailer must be omitted, not fabricated.
type inspectErrTeeMock struct {
	teeMock
}

func (m *inspectErrTeeMock) ExecInspect(_ context.Context, _ string) (devcontainer.ExecInspectResponse, error) {
	return devcontainer.ExecInspectResponse{}, errors.WithDetails("inspect down")
}

func TestTeeExecOutput_InspectErrorWritesUnknownTrailer(t *testing.T) {
	withLogRoot(t)
	mgr := &Manager{Docker: &inspectErrTeeMock{}}
	exe, err := mgr.execClaudeDetached(context.Background(), "cid", "vscode", "", "", StartOpts{Name: "tee", Prompt: "p"})
	if err != nil {
		t.Fatalf("execClaudeDetached: %v", err)
	}
	if exe == nil {
		t.Fatal("expected non-nil execution")
	}
	mgr.teeWG.Wait()
	data, _ := os.ReadFile(filepath.Join(exe.Dir(), "output.log"))
	// A non-numeric "unknown" trailer keeps output.log non-empty without
	// fabricating a code parseExitTrailer would misread.
	if !strings.Contains(string(data), execExitTrailerPrefix+"unknown") {
		t.Fatalf("inspect error must still mark the run end, got %q", string(data))
	}
	// And the outcome is recorded even when the exit code is unknown.
	var oc OutcomeRecord
	if err := readJSONFile(filepath.Join(exe.Dir(), "outcome.json"), &oc); err != nil {
		t.Fatalf("outcome.json must exist on inspect error: %v", err)
	}
	if oc.Reason != "failed" {
		t.Fatalf("outcome reason = %q, want failed", oc.Reason)
	}
}

// TestTeeExecOutput_RecordsOutcomeOnExit is the SC-1688 regression test: a
// detached exec that ends must produce outcome.json from the tee itself, with
// the observed exit code — no Manager.Stop or reap required. Pre-fix the tee
// wrote only output.log, so outcome.json was absent and this fails.
func TestTeeExecOutput_RecordsOutcomeOnExit(t *testing.T) {
	withLogRoot(t)
	mgr := &Manager{Docker: &inspectTeeMock{}}
	exe, err := mgr.execClaudeDetached(context.Background(), "cid", "vscode", "", "", StartOpts{Name: "tee", Prompt: "p"})
	if err != nil {
		t.Fatalf("execClaudeDetached: %v", err)
	}
	if exe == nil {
		t.Fatal("expected non-nil execution")
	}
	mgr.teeWG.Wait()

	var oc OutcomeRecord
	if err := readJSONFile(filepath.Join(exe.Dir(), "outcome.json"), &oc); err != nil {
		t.Fatalf("outcome.json must exist after the exec ends: %v", err)
	}
	if oc.ExitCode != 137 {
		t.Fatalf("outcome exit code = %d, want 137", oc.ExitCode)
	}
	if oc.Reason != "failed" {
		t.Fatalf("outcome reason = %q, want failed", oc.Reason)
	}
}

// TestTeeExecOutput_KeepsTheReapDispositionAndAddsTheExitCode is the SC-1688 /
// SC-4820 reap-path regression test: stopLocked's PreserveExecutionArtifacts
// writes outcome.json{disposition:"reaped"} BEFORE ContainerStop/ContainerRemove,
// which then EOFs the still-live tee. The teardown's disposition must survive
// the tee's later write (SC-1688) AND the tee's exit code must land in the same
// record instead of being discarded by an order-dependent guard (SC-4820) — the
// two writers now own disjoint fields, so both invariants hold from one record.
func TestTeeExecOutput_KeepsTheReapDispositionAndAddsTheExitCode(t *testing.T) {
	withLogRoot(t)
	mgr := &Manager{Docker: &inspectTeeMock{}}
	exe, err := NewExecution(LaunchRecord{ID: newExecID(), Agent: "tee", Prompt: "p", StartedAt: time.Now()})
	if err != nil {
		t.Fatalf("NewExecution: %v", err)
	}
	// Simulate PreserveExecutionArtifacts having already run on the reap path,
	// before the container teardown that will EOF the tee below.
	reapedAt := time.Now()
	if err := exe.RecordDisposition(DispositionReaped, reapedAt, time.Minute); err != nil {
		t.Fatalf("seeding outcome.json: %v", err)
	}

	frames := append(stdoutFrame("OUT"), stderrFrame("ERR")...)
	attach := devcontainer.ExecAttachResponse{Reader: bytesReader(frames), Conn: nopCloser()}
	teeExecOutput(attach, exe, mgr.Docker, "exec-id")

	var oc OutcomeRecord
	if err := readJSONFile(filepath.Join(exe.Dir(), "outcome.json"), &oc); err != nil {
		t.Fatalf("outcome.json must still exist: %v", err)
	}
	if oc.Disposition != DispositionReaped {
		t.Fatalf("outcome disposition = %q, want reaped (teardown classification must survive the tee's EOF write)", oc.Disposition)
	}
	if oc.ExitCode != 137 || oc.Reason != "failed" {
		t.Fatalf("outcome exit_code/reason = %d/%q, want 137/failed (the tee's exit code must survive too)", oc.ExitCode, oc.Reason)
	}
}

func TestListExecutions_NewestFirst(t *testing.T) {
	withLogRoot(t)
	old, err := NewExecution(LaunchRecord{ID: "old", Agent: "a", StartedAt: time.Now().Add(-time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if err := old.RecordProcessEnd(0, true, time.Now(), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := NewExecution(LaunchRecord{ID: "new", Agent: "a", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	execs, err := ListExecutions("a")
	if err != nil {
		t.Fatal(err)
	}
	if len(execs) != 2 {
		t.Fatalf("want 2 executions, got %d", len(execs))
	}
	if execs[0].Launch.ID != "new" {
		t.Fatalf("newest-first violated: %q", execs[0].Launch.ID)
	}
	if execs[0].Outcome != nil {
		t.Fatal("newest run has no outcome yet; want nil")
	}
	if execs[1].Outcome == nil || execs[1].Outcome.Reason != "completed" {
		t.Fatalf("old run outcome not attached: %+v", execs[1].Outcome)
	}
}

func TestListExecutions_MissingAgentIsEmpty(t *testing.T) {
	withLogRoot(t)
	execs, err := ListExecutions("nope")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(execs) != 0 {
		t.Fatalf("want empty, got %d", len(execs))
	}
}

func TestPruneExecutions_DropsOld(t *testing.T) {
	withLogRoot(t)
	if _, err := NewExecution(LaunchRecord{ID: "stale", Agent: "a", StartedAt: time.Now().Add(-100 * 24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewExecution(LaunchRecord{ID: "fresh", Agent: "a", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	removed, err := PruneExecutions()
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("want 1 pruned, got %d", removed)
	}
	execs, _ := ListExecutions("a")
	if len(execs) != 1 || execs[0].Launch.ID != "fresh" {
		t.Fatalf("expected only fresh to remain: %+v", execs)
	}
}

func TestPruneExecutions_RemovesKeptWorktree(t *testing.T) {
	withLogRoot(t)
	wt := filepath.Join(t.TempDir(), "kept-wt")
	if err := os.MkdirAll(wt, 0o700); err != nil {
		t.Fatal(err)
	}
	var removed [][2]string
	prev := gitrepo.WorktreeRemove
	gitrepo.WorktreeRemove = func(_ context.Context, repo, path string) error {
		removed = append(removed, [2]string{repo, path})
		return nil
	}
	t.Cleanup(func() { gitrepo.WorktreeRemove = prev })

	repo := filepath.Join(t.TempDir(), "shared-repo")
	if _, err := NewExecution(LaunchRecord{
		ID: "stale", Agent: "a", StartedAt: time.Now().Add(-100 * 24 * time.Hour), Worktree: wt, RepoDir: repo,
	}); err != nil {
		t.Fatal(err)
	}

	n, err := PruneExecutions()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("want 1 pruned, got %d", n)
	}
	// SC-731 sibling: the parent repo must be the first operand — passing the
	// worktree as both is a no-op that leaks the tree from the repo's registry.
	if len(removed) != 1 || removed[0] != [2]string{repo, wt} {
		t.Fatalf("WorktreeRemove = %v, want [(%s, %s)]", removed, repo, wt)
	}
	if _, statErr := os.Stat(wt); !os.IsNotExist(statErr) {
		t.Fatalf("kept worktree dir should be gone, stat err = %v", statErr)
	}
}

// Regression for SC-4991: a shared project path (mockups/) is bound into the
// container's mount namespace only — it does not exist on the host outside
// the project directory itself. The 90-day retention sweep runs on the HOST
// and must not be able to reach (let alone delete) the project through a
// worktree it is cleaning up, even when the worktree has its own same-named
// directory.
func TestPruneExecutions_KeptWorktreeSweepNeverTouchesTheProject(t *testing.T) {
	withLogRoot(t)
	projectDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projectDir, "mockups"), 0o750); err != nil {
		t.Fatal(err)
	}
	keepFile := filepath.Join(projectDir, "mockups", "keep.txt")
	if err := os.WriteFile(keepFile, []byte("project state"), 0o600); err != nil {
		t.Fatal(err)
	}

	wt := filepath.Join(t.TempDir(), "kept-wt")
	if err := os.MkdirAll(filepath.Join(wt, "mockups"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "mockups", "worktree-only.txt"), []byte("wt state"), 0o600); err != nil {
		t.Fatal(err)
	}

	var removed [][2]string
	prev := gitrepo.WorktreeRemove
	gitrepo.WorktreeRemove = func(_ context.Context, repo, path string) error {
		removed = append(removed, [2]string{repo, path})
		return nil // records only, does not delete — mirrors the real call under test
	}
	t.Cleanup(func() { gitrepo.WorktreeRemove = prev })

	if _, err := NewExecution(LaunchRecord{
		ID: "stale", Agent: "a", StartedAt: time.Now().Add(-100 * 24 * time.Hour),
		Worktree: wt, RepoDir: projectDir,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := PruneExecutions(); err != nil {
		t.Fatal(err)
	}

	if len(removed) != 1 || removed[0] != [2]string{projectDir, wt} {
		t.Fatalf("WorktreeRemove = %v, want [(%s, %s)]", removed, projectDir, wt)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("kept worktree dir should be gone, stat err = %v", err)
	}
	if _, err := os.Stat(keepFile); err != nil {
		t.Fatalf("project file must survive the sweep: %v", err)
	}
}

func TestPruneExecutions_KeepsRecentWorktree(t *testing.T) {
	withLogRoot(t)
	var removed []string
	prev := gitrepo.WorktreeRemove
	gitrepo.WorktreeRemove = func(_ context.Context, _, path string) error {
		removed = append(removed, path)
		return nil
	}
	t.Cleanup(func() { gitrepo.WorktreeRemove = prev })

	if _, err := NewExecution(LaunchRecord{
		ID: "fresh", Agent: "a", StartedAt: time.Now(), Worktree: "/wt/fresh",
	}); err != nil {
		t.Fatal(err)
	}

	n, err := PruneExecutions()
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("want 0 pruned, got %d", n)
	}
	if len(removed) != 0 {
		t.Fatalf("WorktreeRemove = %v, want none for a recent run", removed)
	}
}

func TestStopDisposition(t *testing.T) {
	if stopDisposition(Meta{Status: StatusFailed}) != DispositionReaped {
		t.Fatal("failed status should map to reaped")
	}
	if stopDisposition(Meta{Status: StatusRunning}) != DispositionStopped {
		t.Fatal("running/stop should map to stopped")
	}
}

func TestLookupExecution_PrefersIDThenLatest(t *testing.T) {
	withLogRoot(t)
	if _, err := NewExecution(LaunchRecord{ID: "id1", Agent: "a", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	exe := lookupExecution(Meta{Name: "a", ExecutionID: "id1"})
	if exe == nil || exe.Launch.ID != "id1" {
		t.Fatalf("lookup by id failed: %+v", exe)
	}
	// No id -> falls back to latest.
	exe = lookupExecution(Meta{Name: "a"})
	if exe == nil {
		t.Fatal("expected latest fallback")
	}
	// Unknown agent -> nil.
	if lookupExecution(Meta{Name: "missing"}) != nil {
		t.Fatal("unknown agent should yield nil")
	}
}

func TestHookEventSink_AppendsJSONL(t *testing.T) {
	withLogRoot(t)
	if _, err := NewExecution(LaunchRecord{ID: "run1", Agent: "a", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	HookEventSink(hookevents.Event{EventName: "Stop", AgentName: "a", Timestamp: time.Now()})
	HookEventSink(hookevents.Event{EventName: "Notification", AgentName: "a", Timestamp: time.Now()})

	exe, err := LatestExecution("a")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(exe.Dir(), "hooks.jsonl"))
	if err != nil {
		t.Fatalf("hooks.jsonl not written: %v", err)
	}
	lines := strings.Count(string(data), "\n")
	if lines != 2 {
		t.Fatalf("want 2 json lines, got %d: %q", lines, string(data))
	}

	// Empty agent name is a no-op (no panic, nothing written).
	HookEventSink(hookevents.Event{EventName: "Stop", Timestamp: time.Now()})
}

// TestLatestSessionID covers the join SC-4151 C6 needs: every agent container
// mounts the SAME transcript directory as ~/.claude, so the only record of
// which session belongs to which agent is the run's own hook trail.
func TestLatestSessionID(t *testing.T) {
	withTempLogs(t)

	assert.Empty(t, LatestSessionID("never-ran"), "an agent with no runs names no session")

	exe, err := NewExecution(LaunchRecord{ID: "e1", Agent: "board-SC-1-implementation", StartedAt: time.Now()})
	require.NoError(t, err)
	assert.Empty(t, LatestSessionID("board-SC-1-implementation"), "a run with no hook trail yet names no session")

	HookEventSink(hookevents.Event{EventName: "SessionStart", AgentName: "board-SC-1-implementation", SessionID: "c2848539-5efe-4fe2-b60d-9c73807417ff"})
	assert.Equal(t, "c2848539-5efe-4fe2-b60d-9c73807417ff", LatestSessionID("board-SC-1-implementation"))
	assert.DirExists(t, exe.Dir())
}

func TestSessionForContainer(t *testing.T) {
	withTempLogs(t)
	_, err := NewExecution(LaunchRecord{ID: "e1", Agent: "board-SC-1-prreview", StartedAt: time.Now()})
	require.NoError(t, err)
	HookEventSink(hookevents.Event{EventName: "SessionStart", AgentName: "board-SC-1-prreview", SessionID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"})

	assert.Equal(t, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", SessionForContainer(ContainerPrefix+"board-SC-1-prreview"))
	// Anything this package did not name is not a managed agent.
	assert.Empty(t, SessionForContainer("some-other-container"))
	assert.Empty(t, SessionForContainer(ContainerPrefix))
	assert.Empty(t, SessionForContainer(""))
}
