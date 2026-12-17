package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

// One local slot per guarded Claude serve. This is accidental inheritance
// protection like the parent walk, not authentication against the same UID.
type claudeRecord struct {
	ID, Repo, Dir, Epoch string
	Runner               int
	RunnerBirth          uint64
	Worker               int
	WorkerBirth          uint64
	Session              string
}

func claudeDigest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func claudeRecordPath(cfg *loop.Config, id string) string {
	return filepath.Join(cfg.AgentStateDir(id), "claude-worker.json")
}

func readClaudeRecord(cfg *loop.Config, id string) (r claudeRecord, ok bool) {
	data, err := loop.ReadFileLimit(claudeRecordPath(cfg, id), 4096)
	if err != nil || json.Unmarshal(data, &r) != nil {
		return claudeRecord{}, false
	}
	return r, true
}

func (r claudeRecord) save(cfg *loop.Config) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return atomicWriteSetupState(claudeRecordPath(cfg, r.ID), data)
}

// Called before the wrapper starts. Failure only disables continuity.
func startClaudeRecord(cfg *loop.Config, opts runnerOptions, token string) func() {
	if cfg.Remote != nil || !opts.Guarded || len(opts.WrapperArgs) == 0 || token == "" {
		return func() {}
	}
	spec, ok := wrapperSpecForName(opts.WrapperArgs[0])
	if !ok || spec.Key != "claude" || opts.Vendor != spec.Vendor {
		return func() {}
	}
	r := claudeRecord{ID: opts.AgentID, Repo: cfg.ControlRepo, Dir: cfg.LoopDir, Epoch: claudeDigest(token),
		Runner: os.Getpid(), RunnerBirth: processBirth(os.Getpid())}
	if r.RunnerBirth == 0 {
		return func() {}
	}
	err := loop.WithAgentLock(cfg, r.ID, func() error {
		if err := loop.VerifyFence(cfg, r.ID, token); err != nil {
			return err
		}
		return r.save(cfg)
	})
	if err != nil {
		return func() {}
	}
	return func() {
		_ = loop.WithAgentLock(cfg, r.ID, func() error {
			if current, ok := readClaudeRecord(cfg, r.ID); ok && current.Epoch == r.Epoch {
				return os.Remove(claudeRecordPath(cfg, r.ID))
			}
			return nil
		})
	}
}

// Only an immediate noninteractive command shell may stand between the CLI
// and the launcher. Never search higher for a matching PID.
func commandShell(argv []string) bool {
	if len(argv) < 3 {
		return false
	}
	switch filepath.Base(argv[0]) {
	case "sh", "bash", "zsh", "dash":
	default:
		return false
	}
	for i, arg := range argv[1:] {
		if len(arg) < 2 || arg[0] != '-' || arg[1] == '-' || strings.ContainsRune(arg, 'i') {
			return false
		}
		if strings.ContainsRune(arg, 'c') {
			return i+2 < len(argv)
		}
	}
	return false
}

// A non-exec wrapper can make the foreground client look like a worker and take the only slot.
func (p runnerPath) claudeLauncher(worker int) bool {
	if worker <= 1 || len(p.parents) < 2 {
		return false
	}
	if p.parents[0] == worker {
		return !p.attached || len(p.parents) > 2
	}
	if p.parents[1] != worker || (p.attached && len(p.parents) <= 3) {
		return false
	}
	argv, err := readProcessArgv(p.parents[0])
	return err == nil && commandShell(argv)
}

type claudeAdmission struct {
	cfg    *loop.Config
	path   runnerPath
	record claudeRecord
}

// Require separate birth buckets even on Linux's coarse /proc clock.
func orderedBirths(runner, worker, command uint64) bool {
	return runner > 0 && runner < worker && worker < command
}

func admitClaude(path runnerPath, command, id, repo, dir string, hook []byte) *claudeAdmission {
	session := strings.TrimSpace(os.Getenv("CLAUDE_CODE_SESSION_ID"))
	worker, err := strconv.Atoi(os.Getenv("CLAUDE_PID"))
	token := resolveGuardSession()
	if err != nil || token == "" || session == "" || !path.claudeLauncher(worker) {
		return nil
	}
	if command == "turn-end" || command == "guard" {
		var in struct {
			Event   string `json:"hook_event_name"`
			Session string `json:"session_id"`
		}
		event := "Stop"
		if command == "guard" {
			event = "PreToolUse"
		}
		if json.Unmarshal(hook, &in) != nil || in.Event != event || in.Session != session {
			return nil
		}
	}

	// Use only the absolute local roots pinned by serve. A flag must not
	// redirect a recognized invocation to a different lane or pool.
	lane := os.Getenv("AGENTCHUTE_AGENT_ID")
	root, loopDir := os.Getenv("AGENTCHUTE_CONTROL_REPO"), os.Getenv("AGENTCHUTE_LOOP_DIR")
	if loop.ValidateAgentID(lane) != nil || (id != "" && id != lane) ||
		!filepath.IsAbs(root) || !filepath.IsAbs(loopDir) ||
		(repo != "" && repo != root) || (dir != "" && dir != loopDir) {
		return nil
	}
	cfg := &loop.Config{ControlRepo: root, LoopDir: loopDir}
	r, ok := readClaudeRecord(cfg, lane)
	if !ok || r.ID != lane || r.Repo != root || r.Dir != loopDir || r.Epoch != claudeDigest(token) ||
		r.Runner != path.runner {
		return nil
	}

	birth := processBirth(worker)
	if !orderedBirths(r.RunnerBirth, birth, processBirth(os.Getpid())) {
		return nil
	}
	bound := r
	bound.Worker, bound.WorkerBirth, bound.Session = worker, birth, claudeDigest(session)
	if path.attached {
		if r.Worker != 0 || r.WorkerBirth != 0 || r.Session != "" {
			return nil
		}
	} else if bound != r {
		return nil
	}

	a := &claudeAdmission{cfg, path, bound}
	if !a.valid() {
		return nil
	}
	return a
}

// This extra admission check never replaces the normal send/consume fences.
// Serve is not a subreaper. A second runner cannot adopt the bound
// worker, and a runner interposed below it would fail claudeLauncher.
func (a *claudeAdmission) valid() bool {
	r := a.record
	if processBirth(r.Runner) != r.RunnerBirth {
		return false
	}
	claim, err := loop.ReadServeClaim(a.cfg, r.ID)
	now := time.Now()
	if err != nil || claim.ID != r.ID || claim.PID != r.Runner || claim.ServeToken != resolveGuardSession() ||
		claudeDigest(claim.ServeToken) != r.Epoch ||
		claim.BootRef == "" || claim.BootRef != localBootID() || claim.LastSeen.After(now) || loop.ClaimIsStale(claim, now) {
		return false
	}
	path, _ := walkRunner()
	return path.runner == r.Runner && path.attached == a.path.attached && path.orphan == a.path.orphan &&
		slices.Equal(path.parents, a.path.parents) && path.claudeLauncher(r.Worker) &&
		processBirth(r.Worker) == r.WorkerBirth && processBirth(r.Runner) == r.RunnerBirth
}

// Only a clean attached Stop can fill an empty slot. Concurrent Stops cannot
// replace the winner, even if the original worker has since disappeared.
func (a *claudeAdmission) bind() {
	if a == nil || !a.path.attached {
		return
	}
	r := a.record
	_ = loop.WithAgentLock(a.cfg, r.ID, func() error {
		empty := r
		empty.Worker, empty.WorkerBirth, empty.Session = 0, 0, ""
		if current, ok := readClaudeRecord(a.cfg, r.ID); ok && current == empty && a.valid() {
			return r.save(a.cfg)
		}
		return nil
	})
}
