package agent

import (
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"os"
	osexec "os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/client"

	"github.com/gethuman-sh/human/errors"
	"github.com/gethuman-sh/human/internal/botidentity"
	"github.com/gethuman-sh/human/internal/daemon"
	"github.com/gethuman-sh/human/internal/devcontainer"
	"github.com/gethuman-sh/human/internal/dockerhost"
	"github.com/gethuman-sh/human/internal/gitrepo"
)

// ErrAlreadyRunning is the typed sentinel Start returns (wrapped, so the "name"
// detail survives) when an agent of the same name is already running with a
// live container. Callers — the board launcher and the `human agent start` CLI
// — errors.Is it to treat the single-flight refusal as a benign no-op rather
// than a hard failure (SC-1419).
var ErrAlreadyRunning = stderrors.New("agent already running")

// isDockerUnreachable reports whether err is (or wraps) a Docker daemon
// connection failure. errors.As traverses the wrap chain, so SDK connection
// errors are detected even after tozd/go/errors wrapping.
func isDockerUnreachable(err error) bool {
	return client.IsErrConnectionFailed(err)
}

// validNameRe matches agent names: alphanumeric, hyphens, underscores.
var validNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

func isValidName(name string) bool {
	return validNameRe.MatchString(name)
}

// StartOpts configures an agent start operation.
type StartOpts struct {
	Name        string
	Prompt      string
	Model       string
	SkipPerms   bool
	ConfigDir   string // where .devcontainer/devcontainer.json lives (default: cwd)
	Workspace   string // directory to mount into container (default: cwd)
	Rebuild     bool
	Interactive bool // foreground TTY mode
	// DaemonID is the posting daemon's stable, non-secret identifier. It reaches
	// the container as HUMAN_DAEMON_ID so agent-posted markers (ready-for-review,
	// plan-ready) can be attributed to the machine's bot like daemon-posted ones.
	DaemonID string
	// RunID identifies THIS launch. It reaches the container as HUMAN_RUN_ID and
	// comes back on every hook event the run fires, which is what lets the daemon
	// act on runs it actually started instead of on whatever a hook event claims
	// to be (SC-4082). Unlike Name it is per-launch, so it also tells two runs of
	// the same stage apart — board agents reuse one deterministic name for every
	// rebuild, and a name-keyed identity is what dropped every re-run's exit in
	// SC-201. Empty leaves the run unregistered and the old name-based path in
	// charge.
	RunID string
	// SharedPaths are project-relative directories whose contents belong to the
	// PROJECT, not to this run: they are created if missing and bound over the
	// same path inside the private worktree mount, so a run that never commits
	// and never hands off can still produce output that outlives it. Worktree
	// isolation returns work through git alone, and mockups are neither
	// committed nor handed off — they were written into the worktree and swept
	// with it (SC-4991). Ignored for a non-git workspace, which is not isolated
	// and is already the project.
	SharedPaths []string
}

// Manager orchestrates agent lifecycle using devcontainers.
type Manager struct {
	Docker devcontainer.DockerClient

	// teeWG tracks detached tee goroutines so tests can wait for the output
	// log to be fully flushed before their temp dirs are removed; production
	// callers never wait — the tee outlives the launch by design.
	teeWG sync.WaitGroup
}

// Start creates a new container-based agent.
func (m *Manager) Start(ctx context.Context, opts StartOpts) (Meta, error) {
	if !isValidName(opts.Name) {
		return Meta{}, errors.WithDetails("invalid agent name: must be alphanumeric with hyphens/underscores", "name", opts.Name)
	}

	// Check for existing running agent.
	existing, err := ReadMeta(opts.Name)
	if err == nil && existing.Status == StatusRunning {
		if m.isContainerAlive(ctx, existing.ContainerID) {
			if opts.Interactive {
				// Interactive mode: reuse the running container.
				return existing, nil
			}
			return Meta{}, errors.WrapWithDetails(ErrAlreadyRunning, "agent already running", "name", opts.Name)
		}
		existing.Status = StatusStopped
		existing.StoppedAt = time.Now()
		_ = WriteMeta(existing)
	}

	containerName := ContainerPrefix + opts.Name
	workspace, configDir := resolveDirectories(opts)

	// Isolate the run in a private git worktree so concurrent agents in one
	// project never share HEAD/index/tree. configDir stays the shared repo so
	// persisted Claude auth binds (derived from ProjectDir) survive across runs.
	projectDir := workspace
	workspace, worktree, extraMounts, removeWorktreeOnFailure, err := m.prepareWorkspace(ctx, projectDir, configDir, opts)
	if err != nil {
		return Meta{}, err
	}

	dcMeta, err := m.startDevcontainer(ctx, containerName, configDir, workspace, extraMounts, opts.Rebuild)
	if err != nil {
		removeWorktreeOnFailure()
		// A failure here is most often an unreachable Docker engine. Surface an
		// actionable error naming the active context and attempted endpoint
		// instead of the opaque generic message.
		if isDockerUnreachable(err) {
			return Meta{}, dockerhost.UnreachableError(err, dockerhost.Resolve())
		}
		return Meta{}, errors.WrapWithDetails(err, "starting agent container", "name", opts.Name)
	}

	var executionID string
	if !opts.Interactive && opts.Prompt != "" {
		exe, err := m.execClaudeDetached(ctx, dcMeta.ContainerID, dcMeta.RemoteUser, worktree, projectDir, opts)
		if err != nil {
			// The agent process never started; don't leave a container tracked
			// as a running agent. Best-effort teardown, then surface the error.
			if exe != nil {
				// The process never started, so no exit code exists to record —
				// haveExit false, which reads as "failed" without fabricating a 0.
				_ = exe.RecordProcessEnd(0, false, time.Now(), time.Since(exe.Launch.StartedAt))
			}
			timeout := 10
			_ = m.Docker.ContainerStop(ctx, dcMeta.ContainerID, &timeout)
			_ = m.Docker.ContainerRemove(ctx, dcMeta.ContainerID, devcontainer.ContainerRemoveOptions{Force: true})
			removeWorktreeOnFailure()
			return Meta{}, errors.WrapWithDetails(err, "launching agent process", "name", opts.Name)
		}
		if exe != nil {
			executionID = exe.Launch.ID
		}
	}

	meta := Meta{
		Name: opts.Name, ContainerID: dcMeta.ContainerID, ContainerName: containerName,
		Cwd: workspace, Prompt: opts.Prompt,
		Status: StatusRunning, CreatedAt: time.Now(), SkipPerms: opts.SkipPerms,
		Model: opts.Model, ConfigDir: configDir, ImageName: dcMeta.ImageName,
		RemoteUser: dcMeta.RemoteUser, ExecutionID: executionID,
		ProjectDir: projectDir, Worktree: worktree,
	}
	if err := WriteMeta(meta); err != nil {
		return Meta{}, err
	}
	return meta, nil
}

// worktreeGitDir names the parent repo's .git for a worktree workspace — a
// worktree's .git FILE points there by absolute host path, so the container
// must bind it alongside (ticket 482). Shared-checkout runs (no worktree)
// carry their .git inside the source mount and need nothing extra.
func worktreeGitDir(projectDir, worktree string) string {
	if worktree == "" {
		return ""
	}
	return filepath.Join(projectDir, ".git")
}

func resolveDirectories(opts StartOpts) (workspace, configDir string) {
	workspace = opts.Workspace
	if workspace == "" {
		workspace = "."
	}
	// Must be absolute: it becomes projectDir, which worktreeGitDir joins
	// with ".git" to produce a Docker bind-mount source — Docker rejects a
	// relative mount path outright ("invalid mount path: '.git' must be
	// absolute") whenever a caller (e.g. the CLI's default "." workspace)
	// leaves it relative.
	if abs, err := filepath.Abs(workspace); err == nil {
		workspace = abs
	}
	configDir = opts.ConfigDir
	if configDir == "" {
		// Check .humanconfig for devcontainer.configdir.
		if hcfg, err := devcontainer.LoadHumanConfig(workspace); err == nil && hcfg.ConfigDir != "" {
			configDir = hcfg.ConfigDir
			if !filepath.IsAbs(configDir) {
				configDir = filepath.Join(workspace, configDir)
			}
		} else {
			configDir = workspace
		}
	}
	return
}

func (m *Manager) startDevcontainer(ctx context.Context, containerName, configDir, workspace string, extraMounts []devcontainer.Mount, rebuild bool) (*devcontainer.Meta, error) {
	// Ensure daemon is running and reachable from containers (0.0.0.0).
	daemonInfo := m.ensureDaemonForContainers(configDir)

	dcMgr := &devcontainer.Manager{Docker: m.Docker}
	return dcMgr.Up(ctx, devcontainer.UpOptions{
		ProjectDir:    configDir,
		ContainerName: containerName,
		SourceDir:     workspace,
		ExtraMounts:   extraMounts,
		Rebuild:       rebuild,
		DaemonInfo:    daemonInfo,
		Out:           os.Stderr,
	})
}

// execClaudeDetached launches the agent's `claude <buildArgs> <extraArgs> -p
// <prompt>` process inside the container and detaches. The prompt is passed as a
// discrete argv element (no intermediate shell), so multi-word prompts and shell
// metacharacters can neither be word-split nor injected. extraArgs carries
// follow-up flags (e.g. "--continue") so SendMessage can resume the agent's
// existing session; Start passes none. Errors are returned so a failed launch is
// not silently reported as a running agent.
func (m *Manager) execClaudeDetached(ctx context.Context, containerID, remoteUser, worktree, repoDir string, opts StartOpts, extraArgs ...string) (*Execution, error) {
	claudeArgs := m.BuildClaudeArgs(opts)
	claudeArgs = append(claudeArgs, extraArgs...)
	claudeArgs = append(claudeArgs, "-p", opts.Prompt)
	cmd := append([]string{"claude"}, claudeArgs...)
	// A headless run's own Task delegation is pinned to the foreground (see the
	// embedded skill prompts), but this is a backstop against any that isn't: it
	// removes the CLI's own background-task wait ceiling so a stray backgrounded
	// subagent is waited for indefinitely rather than silently killed at 10
	// minutes and misreported as "finished without posting the handoff" (SC-3284).
	env := []string{"HUMAN_AGENT_NAME=" + opts.Name, "HUMAN_DAEMON_ID=" + opts.DaemonID, "CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0"}
	if opts.RunID != "" {
		env = append(env, "HUMAN_RUN_ID="+opts.RunID)
	}
	// Attribute the agent's commits to the bot so authorship alone separates
	// agent work from developer work (SC-371). A config read failure must never
	// fail the launch — fall back to the default identity.
	id, loadErr := botidentity.Load(repoDir)
	if loadErr != nil {
		id = botidentity.Identity{Name: botidentity.DefaultName, Email: botidentity.DefaultEmail}
	}
	env = append(env, id.GitEnv()...)
	execID, err := m.Docker.ExecCreate(ctx, containerID, cmd, devcontainer.ExecOptions{
		User: remoteUser, AttachStdout: true, AttachStderr: true,
		Env: env,
	})
	if err != nil {
		return nil, errors.WrapWithDetails(err, "creating agent exec")
	}

	// The commit is read before the process starts, so nothing the run does
	// can move it first. An unreadable one is left empty: readers treat that
	// as "unknown", never as a commit.
	startCommit := ""
	if worktree != "" {
		startCommit, _ = gitrepo.RevParse(ctx, worktree, "HEAD")
	}

	// Record the exact launch before detaching. A log-store failure must not
	// block launching the agent — degrade to no tee rather than failing Start.
	exe, logErr := NewExecution(LaunchRecord{
		ID: newExecID(), Agent: opts.Name, Prompt: opts.Prompt,
		Argv: cmd, Model: opts.Model, ContainerID: containerID, StartedAt: time.Now(),
		Worktree: worktree, RepoDir: repoDir, StartCommit: startCommit,
	})

	// ExecAttach starts the exec; closing the hijacked stream detaches without
	// stopping the process, which keeps running in the container.
	attach, err := m.Docker.ExecAttach(ctx, execID)
	if err != nil {
		return exe, errors.WrapWithDetails(err, "starting agent exec")
	}

	if logErr == nil && exe != nil {
		// The tee goroutine owns the attach and closes it on stream EOF (the
		// exec exiting), so launch returns immediately while the detached
		// stdout/stderr is durably persisted to the host.
		m.teeWG.Go(func() {
			teeExecOutput(attach, exe, m.Docker, execID)
		})
	} else {
		_ = attach.Close()
	}
	return exe, nil
}

// execExitTrailerPrefix marks the machine-parsable last line the tee appends to
// output.log once the exec ends. It lives in the log itself (not outcome.json)
// so it survives artifact preservation overwrites and stays visible to anyone
// reading the raw log; DiagnoseFailure parses it back out.
const execExitTrailerPrefix = "[human] claude exec exited with code "

// teeExecOutput demuxes the detached agent's multiplexed stdout/stderr into the
// execution's host output log until the stream ends (the exec exits), then
// closes the attach. This is the durability path the detached launch never had:
// without it the output is unrecoverable once the container is gone.
func teeExecOutput(attach devcontainer.ExecAttachResponse, exe *Execution, docker devcontainer.DockerClient, execID string) {
	defer func() { _ = attach.Close() }()
	w, err := exe.OutputWriter()
	if err != nil {
		return
	}
	defer func() { _ = w.Close() }()
	// stdout and stderr both go to the one host log; StdCopy demuxes the frames.
	_, _ = devcontainer.StdCopy(w, w, attach.Reader)

	// Stream EOF means the exec ended — the only moment anyone knows its exit
	// code. Record the outcome and an end-of-run trailer HERE so every exec end,
	// normal or abnormal, is durably diagnosable independent of container
	// teardown (SC-1688): an in-container review that dies while its warm
	// container stays up hits no Manager.Stop/reap and would otherwise leave an
	// empty log and no outcome.json.
	exitCode, haveExit := inspectExecExit(docker, execID)
	writeExecExitTrailer(w, exitCode, haveExit)
	recordExecOutcome(exe, exitCode, haveExit)
}

// inspectExecExit reports the ended exec's exit code. haveExit is false when the
// code cannot be established (no docker client, an ExecInspect error, or a still-
// running process), so callers never fabricate a numeric code.
func inspectExecExit(docker devcontainer.DockerClient, execID string) (code int, haveExit bool) {
	if docker == nil {
		return 0, false
	}
	inspect, err := docker.ExecInspect(context.Background(), execID)
	if err != nil || inspect.Running {
		return 0, false
	}
	return inspect.ExitCode, true
}

// writeExecExitTrailer appends the machine-parsable end-of-run line. A known code
// is written numerically; an unknown code is written as a non-numeric "unknown"
// suffix that parseExitTrailer skips — this keeps output.log from ever being a
// silent 0-byte void (SC-1688) without fabricating a code diagnosis would misread.
func writeExecExitTrailer(w io.Writer, code int, haveExit bool) {
	if haveExit {
		_, _ = fmt.Fprintf(w, "\n%s%d\n", execExitTrailerPrefix, code)
		return
	}
	_, _ = fmt.Fprintf(w, "\n%sunknown\n", execExitTrailerPrefix)
}

// recordExecOutcome writes the tee's half of outcome.json at stream EOF: the
// exit code, and whether the process completed or failed. It writes
// unconditionally — the guard that used to make it skip an existing record
// (SC-1688) protected teardown's classification by discarding the only
// observation of the exit code, which made the ORDER of the two writers decide
// the record instead of what each of them knew (SC-4820). The two now own
// disjoint fields, so neither can clobber the other and precedence no longer
// depends on who ran first.
func recordExecOutcome(exe *Execution, code int, haveExit bool) {
	_ = exe.RecordProcessEnd(code, haveExit, time.Now(), time.Since(exe.Launch.StartedAt))
}

// agentLocks serialises lifecycle operations per agent name. Stop/Delete can be
// invoked concurrently for the same agent by independent daemon goroutines
// (cleanup sweep, zombie sweep, an explicit stop request), each through its own
// Manager instance; the shared resource is the on-disk metadata file, so the
// lock has to live at package scope rather than on Manager.
var (
	agentLocksMu sync.Mutex
	agentLocks   = map[string]*sync.Mutex{}
)

func lockAgent(name string) func() {
	agentLocksMu.Lock()
	mu, ok := agentLocks[name]
	if !ok {
		mu = &sync.Mutex{}
		agentLocks[name] = mu
	}
	agentLocksMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// Stop stops and removes an agent's container.
func (m *Manager) Stop(ctx context.Context, name string) error {
	defer lockAgent(name)()
	return m.stopLocked(ctx, name)
}

// stopLocked is the body of Stop; callers must already hold the per-name lock.
func (m *Manager) stopLocked(ctx context.Context, name string) error {
	meta, err := ReadMeta(name)
	if err != nil {
		return err
	}

	if meta.ContainerID != "" {
		// Persist the transcript and outcome before the container (and its
		// ~/.claude/projects transcript) are destroyed — the whole point of
		// SC-216.
		PreserveExecutionArtifacts(ctx, m.Docker, meta)
		timeout := 10
		_ = m.Docker.ContainerStop(ctx, meta.ContainerID, &timeout)
		_ = m.Docker.ContainerRemove(ctx, meta.ContainerID, devcontainer.ContainerRemoveOptions{Force: true})
		// Clean up devcontainer metadata to avoid stale entries.
		_ = devcontainer.DeleteMeta(meta.Name)
	}

	// Worktree lifecycle rides this choke point. The gate is positive success,
	// not "did not fail": only a run that posted its handoff (work committed on a
	// branch) has its private worktree removed. Every other ending — a reaped
	// run, or a clean exit that never handed off — KEEPS the worktree beside its
	// execution log for forensics/resume, swept later by PruneExecutions. A
	// no-handoff exit 0 is precisely the data-loss case where uncommitted work
	// exists to lose, so it must default to keep (SC-731).
	//
	// But keeping the FILES must not keep the BRANCH: a kept worktree still owns
	// refs/heads/<branch>, which freezes the shared repo's local branch so a
	// fetch cannot fast-forward it, and a later deploy republishes that frozen
	// tip over newer origin work (SC-2322). Detaching HEAD to the same commit
	// releases only the branch ownership; the forensic files and the 90-day
	// retention are untouched. Both operations are best-effort — a failure here
	// must never block the stop from recording StatusStopped.
	if meta.Worktree != "" && meta.ProjectDir != "" {
		if meta.Handoff {
			_ = gitrepo.WorktreeRemove(ctx, meta.ProjectDir, meta.Worktree)
		} else {
			_ = gitrepo.WorktreeDetach(ctx, meta.Worktree)
		}
	}

	meta.Status = StatusStopped
	meta.StoppedAt = time.Now()
	return WriteMeta(meta)
}

// Delete stops the container and deletes the agent metadata so no trace
// remains. Best-effort: always deletes metadata even if container cleanup fails.
// The whole sequence holds the per-name lock so a concurrent Stop cannot
// re-create the metadata file after DeleteMeta removes it.
func (m *Manager) Delete(ctx context.Context, name string) error {
	defer lockAgent(name)()
	_ = m.stopLocked(ctx, name)
	return DeleteMeta(name)
}

// MarkHandoff records that the named agent's run reached a positive success
// signal (its board stage posted a done/handoff marker), authorizing stopLocked
// to reclaim the run's private worktree. Best-effort and idempotent: it takes
// the per-name lock, is a no-op when the meta is missing (already torn down),
// and re-marking an already-flagged run is harmless. Fired from the daemon's
// board-failure watcher on the clean-finish branch, mirroring onReaped.
func MarkHandoff(name string) {
	defer lockAgent(name)()
	meta, err := ReadMeta(name)
	if err != nil {
		return
	}
	if meta.Handoff {
		return
	}
	meta.Handoff = true
	_ = WriteMeta(meta)
}

// Attach returns the container name for docker exec -it.
func (m *Manager) Attach(_ context.Context, name string) (Meta, error) {
	meta, err := ReadMeta(name)
	if err != nil {
		return Meta{}, err
	}
	if meta.ContainerName == "" {
		return Meta{}, errors.WithDetails("agent has no container", "name", name)
	}
	return meta, nil
}

// SendMessage delivers a follow-up prompt to a running agent by launching a new
// detached `claude -p --continue "<message>"` exec in the agent's existing
// container. --continue resumes the agent's most recent conversation (the run's
// isolated worktree holds exactly one), so the message lands in the same
// session. Output is teed to a fresh execution log, which becomes the current
// run so `logs --follow` and artifact preservation target the follow-up turn.
func (m *Manager) SendMessage(ctx context.Context, name, message string) error {
	if message == "" {
		return errors.WithDetails("message must not be empty", "name", name)
	}
	// Hold the per-name lock so a concurrent stop/delete cannot race the meta
	// write below, mirroring the other lifecycle methods.
	defer lockAgent(name)()

	meta, err := ReadMeta(name)
	if err != nil {
		return err
	}
	if meta.Status != StatusRunning || !m.isContainerAlive(ctx, meta.ContainerID) {
		return errors.WithDetails("agent is not running", "name", name)
	}

	opts := StartOpts{
		Name:      meta.Name,
		Prompt:    message,
		Model:     meta.Model,
		SkipPerms: meta.SkipPerms,
	}
	exe, err := m.execClaudeDetached(ctx, meta.ContainerID, meta.RemoteUser, meta.Worktree, meta.ProjectDir, opts, "--continue")
	if err != nil {
		return errors.WrapWithDetails(err, "sending message to agent", "name", name)
	}
	// Point the agent's meta at the new run so logs --follow and artifact
	// preservation target the follow-up turn.
	if exe != nil {
		meta.ExecutionID = exe.Launch.ID
		if err := WriteMeta(meta); err != nil {
			return err
		}
	}
	return nil
}

// Refresh syncs metadata with actual container state.
func (m *Manager) Refresh(ctx context.Context) error {
	metas, err := ListMetas()
	if err != nil {
		return err
	}
	for _, meta := range metas {
		if meta.Status != StatusRunning {
			continue
		}
		if !m.isContainerAlive(ctx, meta.ContainerID) {
			meta.Status = StatusStopped
			meta.StoppedAt = time.Now()
			_ = WriteMeta(meta)
		}
	}
	return nil
}

// isContainerAlive checks if a container is running via Docker inspect.
func (m *Manager) isContainerAlive(ctx context.Context, containerID string) bool {
	if containerID == "" {
		return false
	}
	resp, err := m.Docker.ContainerInspect(ctx, containerID)
	if err != nil {
		return false
	}
	return resp.State.Running
}

// BuildClaudeArgs constructs Claude Code CLI arguments.
func (m *Manager) BuildClaudeArgs(opts StartOpts) []string {
	var args []string
	if opts.SkipPerms {
		args = append(args, "--dangerously-skip-permissions")
	} else {
		args = append(args, "--permission-mode=auto")
	}
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	return args
}

// ensureDaemonForContainers makes sure the daemon is running and accessible
// from Docker containers (listening on 0.0.0.0, not just 127.0.0.1).
func (m *Manager) ensureDaemonForContainers(projectDir string) *daemon.DaemonInfo {
	// The host containers can reach the daemon on, without exposing it to the
	// LAN (never 0.0.0.0): the docker bridge gateway on native Linux Docker,
	// loopback on Docker Desktop (host.docker.internal forwards to loopback).
	want := devcontainer.ContainerReachableHost()

	info, err := daemon.ReadInfo()
	if err == nil && info.IsReachable() {
		host, _, _ := strings.Cut(info.Addr, ":")
		if host == want {
			// Already container-reachable — no restart. On Docker Desktop the
			// daemon starts on loopback and stays there, so this is a no-op.
			return &info
		}
		// Bound to a different interface (e.g. loopback while Docker started
		// after the daemon on Linux) — rebind so containers can reach it.
		_, _ = fmt.Fprintf(os.Stderr, "Restarting daemon on %s for container access...\n", want)
		m.restartDaemon(projectDir, want)
		if newInfo, readErr := daemon.ReadInfo(); readErr == nil {
			return &newInfo
		}
		return &info
	}

	// Daemon not running. Start it on the container-reachable host.
	_, _ = fmt.Fprintf(os.Stderr, "Starting daemon for container access on %s...\n", want)
	m.restartDaemon(projectDir, want)
	if newInfo, readErr := daemon.ReadInfo(); readErr == nil {
		return &newInfo
	}
	return nil
}

// restartDaemon stops any running daemon and starts a new one on the given host.
func (m *Manager) restartDaemon(projectDir, host string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}

	_ = osexec.Command(exe, "daemon", "stop").Run() // #nosec G204 -- own binary

	addr := fmt.Sprintf("%s:%d", host, daemon.DefaultPort)
	chromeAddr := fmt.Sprintf("%s:%d", host, daemon.DefaultChromePort)
	proxyAddr := fmt.Sprintf("%s:%d", host, daemon.DefaultProxyPort)

	child := osexec.Command(exe, "daemon", "start", // #nosec G204 -- own binary
		"--addr", addr,
		"--chrome-addr", chromeAddr,
		"--proxy-addr", proxyAddr,
		"--project", projectDir,
	)
	child.Stdout = os.Stderr
	child.Stderr = os.Stderr
	_ = child.Run()

	// Poll for readiness.
	for range 30 {
		if info, readErr := daemon.ReadInfo(); readErr == nil && info.IsReachable() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
