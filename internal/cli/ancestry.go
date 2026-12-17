package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// ancestry.go — does this process run under the serve that pinned its env?
//
// serve pins identity and the fence into its child's env (runnerChildEnv), and
// every lane command trusts that env first: discovery prefers
// AGENTCHUTE_CONTROL_REPO over cwd, the guard session IS the serve token. That
// assumes the wrapper runs its hooks and tool commands in its own process tree.
// codex 0.161 broke it: TUI sessions run through one shared per-user daemon that
// kept the env of the serve which launched codex first, so every codex lane's
// hooks and sends acted as that lane, in that pool (review 2026-10-08, H1).
//
// AGENTCHUTE_RUNNER_PID names the serve. A real lane process descends from it
// (hook → shell → wrapper → serve); a daemon child does not (its parent is
// init/launchd), and neither does a background job orphaned by its shell.

// errForeignRunnerEnv is the refusal: the env names a runner this process does
// not run under.
var errForeignRunnerEnv = errors.New("agentchute: this process carries a runner's env but does not run under that runner")

// errAncestryUnsupported means the platform has no parent lookup; the check is
// skipped rather than guessed.
var errAncestryUnsupported = errors.New("process ancestry is not available on this platform")

// parentPIDOf returns pid's parent. Platform files supply it; tests replace it.
var parentPIDOf = platformParentPID
var processBirth = platformProcessBirth

// maxAncestryHops bounds the walk. Real chains are a handful deep; the bound
// only stops a lookup that cycles.
const maxAncestryHops = 64

// runnerAncestryCheck returns nil when AGENTCHUTE_RUNNER_PID is unset (a
// hand-run session) or is this process or one of its ancestors. It returns
// errForeignRunnerEnv when the walk reaches init without meeting the runner, or
// the value is not a pid. Any other error means the walk could not finish —
// that proves nothing either way, and callers treat it as a warning.
func runnerAncestryCheck() error {
	_, err := walkRunner()
	return err
}

// Only a positive walk may bind a worker. A miss must reach init to use one.
// A skipped, incomplete or cyclic walk supplies neither kind of evidence.
type runnerPath struct {
	runner           int
	parents          []int
	attached, orphan bool
}

func walkRunner() (path runnerPath, err error) {
	if err := recoverServeIdentity(false); err != nil {
		return path, err
	}
	raw := strings.TrimSpace(os.Getenv("AGENTCHUTE_RUNNER_PID"))
	if raw == "" {
		return path, nil
	}
	want, err := strconv.Atoi(raw)
	if err != nil || want <= 0 {
		return path, fmt.Errorf("%w: AGENTCHUTE_RUNNER_PID=%q is not a pid", errForeignRunnerEnv, raw)
	}
	// Compare every pid on the chain — init included — before stopping there:
	// a serve running as PID 1 (a container's init) is a real runner, and
	// stopping at a parent of 1 before visiting it refused all its descendants
	// (PR #211 gate, codex).
	path.runner = want
	pid := os.Getpid()
	for hop := 0; hop < maxAncestryHops; hop++ {
		if pid == want {
			path.attached = true
			return path, nil
		}
		if pid <= 1 {
			path.orphan = pid == 1
			break
		}
		ppid, err := parentPIDOf(pid)
		if errors.Is(err, errAncestryUnsupported) {
			return path, nil
		}
		if err != nil {
			return path, fmt.Errorf("cannot confirm this process runs under AGENTCHUTE_RUNNER_PID=%d: parent of pid %d: %w", want, pid, err)
		}
		if ppid == pid || slices.Contains(path.parents, ppid) {
			break
		}
		path.parents = append(path.parents, ppid)
		pid = ppid
	}
	return path, fmt.Errorf("%w: AGENTCHUTE_RUNNER_PID=%d is not an ancestor of this process (pid %d), so its AGENTCHUTE_* env belongs to another lane — a shared daemon or background host started it (codex 0.161: relaunch the lane with --no-daemon); run this from the lane's own session",
		errForeignRunnerEnv, want, os.Getpid())
}

// Preserve the existing warning policy for lookup failures. Only Claude Stop
// may record a passing path. A verified detached path is read-only.
func requireRunnerAncestry(command, id, repo, dir string, hook []byte) (*claudeAdmission, error) {
	path, err := walkRunner()
	if path.orphan || (path.attached && command == "turn-end") {
		if a := admitClaude(path, command, id, repo, dir, hook); a != nil {
			return a, nil
		}
	}
	if err != nil && !errors.Is(err, errForeignRunnerEnv) {
		fmt.Fprintf(os.Stderr, "warning: agentchute %s: %v\n", command, err)
		return nil, nil
	}
	return nil, err
}

// warnRunnerAncestry is the fail-open policy, for hook commands that must never
// block the harness (guard, pending, self-check): it prints one stderr line and
// reports whether the env is this process's own.
func warnRunnerAncestry(command string) bool {
	err := runnerAncestryCheck()
	if err == nil {
		return true
	}
	fmt.Fprintf(os.Stderr, "warning: agentchute %s: %v\n", command, err)
	return !errors.Is(err, errForeignRunnerEnv)
}
