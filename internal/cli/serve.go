package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/agentchute/agentchute/internal/hubclient"
	"github.com/agentchute/agentchute/internal/loop"
	"github.com/agentchute/agentchute/internal/op"
	runnerpty "github.com/agentchute/agentchute/internal/runner/pty"
)

const (
	defaultRunnerIntervalSeconds = 5
	// minServeIntervalSeconds floors --interval (v2.5 plan B5: relocated from
	// the now-deleted internal/loop/poller.go's MinPollerIntervalSeconds,
	// which this same value validated for both the detached poller and
	// serve).
	minServeIntervalSeconds = 5
	defaultRunnerIdleGrace  = 2 * time.Second
	defaultRunnerBusyGrace  = 30 * time.Second
	defaultRunnerPrompt     = "[agentchute] check inbox"

	bracketedPasteStart = "\x1b[200~"
	bracketedPasteEnd   = "\x1b[201~"
	codexEnhancedEnter  = "\x1b[13;1u"
)

// recueInterval bounds how often the runner re-cues while unread mail sits in
// the inbox and the last cue hasn't been consumed (v2.5 plan A2 / decision
// §8). Package var (not a const) ONLY so tests can shrink it (same pattern as
// seqRecentWindow/leaseTimeout); production keeps 60s. Do not
// shrink below ~10s in production: it must stay well above IdleGrace so
// re-cues never chase their own echo.
var recueInterval = 60 * time.Second

// sweepInterval bounds how often the runner's poll tick runs
// SweepStaleRegistrations (v2.5 plan B1, C11). Package var (same pattern as
// recueInterval/leaseTimeout) so tests can shrink it; production keeps 10m —
// hygiene stays lazy but bounded, and boot already covers a pool whose only
// runner is offline.
var sweepInterval = 10 * time.Minute

type interruptPolicy string

const (
	interruptAfterIdle  interruptPolicy = "after-idle"
	interruptAfterGrace interruptPolicy = "after-grace"
	interruptAlways     interruptPolicy = "always"
)

type runnerOptions struct {
	AgentID         string
	Vendor          string
	ControlRepo     string
	LoopDir         string
	IntervalSeconds int
	InterruptPolicy interruptPolicy
	Prompt          string
	IdleGrace       time.Duration
	BusyGrace       time.Duration
	WrapperArgs     []string
	ShimName        string // ac-* launcher shim that started this lane (provenance).
	Guarded         bool   // wrapper's hooks can clear the guard latch (v2.5 A7/C22); serve exports AGENTCHUTE_GUARD=1 only when true.
	VendorProvided  bool
	Relaunch        bool
	RelaunchSet     bool

	Attention          string
	IgnoredTypingFlags []string
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var opts runnerOptions
	var idleGrace, busyGrace time.Duration
	fs.StringVar(&opts.Attention, "attention", loop.AttentionAuto, "auto|manual")
	fs.StringVar(&opts.AgentID, "as", "", "agent id to act as (or $AGENTCHUTE_AGENT_ID)")
	fs.StringVar(&opts.Vendor, "vendor", "", "vendor or origin (e.g., anthropic, openai, google, xai, meta)")
	fs.StringVar(&opts.ControlRepo, "control-repo", "", "control repo path (or AGENTCHUTE_CONTROL_REPO)")
	fs.StringVar(&opts.LoopDir, "loop-dir", "", "loop dir path (or AGENTCHUTE_LOOP_DIR)")
	fs.IntVar(&opts.IntervalSeconds, "interval", defaultRunnerIntervalSeconds, "inbox poll interval in seconds")
	fs.Var((*interruptPolicyFlag)(&opts.InterruptPolicy), "interrupt-policy", "after-idle|after-grace|always")
	fs.StringVar(&opts.Prompt, "prompt", defaultRunnerPrompt, "prompt injected when mail arrives")
	fs.DurationVar(&idleGrace, "idle-grace", defaultRunnerIdleGrace, "quiet period before a wrapper is considered idle")
	fs.DurationVar(&busyGrace, "busy-grace", defaultRunnerBusyGrace, "busy period before after-grace sends Ctrl-C")
	fs.StringVar(&opts.ShimName, "shim-name", "", "ac-* launcher shim that started this lane (provenance; set by the shim)")
	fs.BoolVar(&opts.Relaunch, "relaunch", false, "relaunch a remote lane after channel loss (default true for remote lanes)")
	if err := fs.Parse(args); err != nil {
		return runUsage(err)
	}
	if err := validateAttention(opts.Attention); err != nil {
		return err
	}
	// A serve typed inside a lane does not act as that lane (opus-xhigh S7).
	dropNestedLaneIdentity("serve")
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "vendor":
			opts.VendorProvided = true
		case "relaunch":
			opts.RelaunchSet = true
		case "interrupt-policy", "prompt", "idle-grace", "busy-grace":
			if opts.Attention == loop.AttentionManual {
				opts.IgnoredTypingFlags = append(opts.IgnoredTypingFlags, "--"+f.Name)
			}
		}
	})

	if opts.IntervalSeconds < minServeIntervalSeconds {
		return fmt.Errorf("--interval must be >= %d seconds", minServeIntervalSeconds)
	}
	if opts.InterruptPolicy == "" {
		opts.InterruptPolicy = interruptAfterIdle
	}
	if !validInterruptPolicy(opts.InterruptPolicy) {
		return fmt.Errorf("--interrupt-policy must be one of after-idle, after-grace, always")
	}
	opts.Prompt = strings.TrimSpace(opts.Prompt)
	if opts.Prompt == "" {
		return fmt.Errorf("--prompt must not be empty")
	}
	if idleGrace <= 0 {
		return fmt.Errorf("--idle-grace must be > 0")
	}
	if busyGrace <= 0 {
		return fmt.Errorf("--busy-grace must be > 0")
	}
	opts.IdleGrace = idleGrace
	opts.BusyGrace = busyGrace
	opts.WrapperArgs = fs.Args()
	if len(opts.WrapperArgs) == 0 {
		return runUsage(fmt.Errorf("missing wrapper command after --"))
	}
	opts.Vendor = strings.TrimSpace(opts.Vendor)
	launchedWrapper := ""
	hookWrapperName := "" // whose hook template to refresh; "" when the binary does not load it
	launchedSpec := wrapperSpec{}
	if spec, ok := wrapperSpecForName(filepath.Base(opts.WrapperArgs[0])); ok {
		if opts.Vendor == "" {
			opts.Vendor = spec.Vendor
		}
		launchedSpec = spec
		launchedWrapper = spec.AgentID
		hookWrapperName = spec.AgentID
		// Guarded follows the BINARY, not the spec (opus-xhigh H5): `ac serve
		// gemini` resolving to `agy` must not arm a latch no hook will clear,
		// and must not rewrite a .gemini/settings.json that agy never reads.
		var reason string
		opts.Guarded, reason = spec.guardedFor(opts.WrapperArgs[0])
		if reason != "" {
			fmt.Fprintf(os.Stderr, "agentchute serve: %s\n", reason)
			hookWrapperName = ""
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := discoverConfig(loop.DiscoverOpts{
		ControlRepoFlag: opts.ControlRepo,
		LoopDirFlag:     opts.LoopDir,
		Cwd:             cwd,
		EnvControlRepo:  os.Getenv("AGENTCHUTE_CONTROL_REPO"),
		EnvLoopDir:      os.Getenv("AGENTCHUTE_LOOP_DIR"),
	})
	if err != nil {
		return err
	}
	if opts.RelaunchSet && cfg.Remote == nil {
		return fmt.Errorf("--relaunch is only valid for a remote serve")
	}
	if cfg.Remote != nil && !opts.RelaunchSet {
		opts.Relaunch = true
	}
	fallbackID := ""
	if launchedWrapper != "" {
		if _, lookupErr := exec.LookPath(opts.WrapperArgs[0]); lookupErr == nil {
			fallbackID = launchedWrapper
		}
	}
	opts.AgentID, err = resolveAgentID(opts.AgentID, cfg, fallbackID)
	if err != nil {
		return err
	}
	if err := loop.ValidateAgentID(opts.AgentID); err != nil {
		return err
	}
	if cfg.Remote == nil {
		opts.Vendor = resolveAgentVendor(opts.Vendor, opts.AgentID, cfg)
	}
	if cfg.Remote == nil && opts.Vendor == "" {
		return fmt.Errorf("missing --vendor (recommended values: anthropic, openai, google, meta)")
	}
	if opts.Vendor != "" {
		if err := loop.ValidateAgentID(opts.Vendor); err != nil {
			return fmt.Errorf("--vendor: %w", err)
		}
	}
	// serve creates a missing hook file but never rewrites an existing one
	// (opus-xhigh S3): an out-of-date file is refused with the repair
	// command, and on a remote lane whose control repo is only its working
	// directory nothing is written at all — the lane then launches unguarded
	// unless its hook file is already current.
	unguardedNote, err := prepareServeHook(cfg.ControlRepo, hookWrapperName)
	if err != nil {
		return fmt.Errorf("serve: %s hook: %w", hookWrapperName, err)
	}
	if unguardedNote != "" {
		fmt.Fprintf(os.Stderr, "agentchute serve: %s\n", unguardedNote)
		opts.Guarded = false
	}
	// Claude Code skips every hook when `disableAllHooks` resolves to true:
	// a latch armed then is one no Stop hook would clear, and the guard
	// would never run. Launch UNGUARDED and say where the setting is.
	if launchedSpec.Key == "claude" && opts.Guarded {
		if where, off := claudeHooksDisabled(cfg.ControlRepo, opts.WrapperArgs[1:]); off {
			fmt.Fprintf(os.Stderr, "agentchute serve: Claude Code hooks are switched off (disableAllHooks: true in %s), so agentchute's guard and end-of-turn hooks will not run; launching UNGUARDED — commit mail with `agentchute ack` yourself, or remove the setting and relaunch\n", where)
			opts.Guarded = false
		}
	}
	// codex trusts hooks per position in ~/.codex/config.toml (opus-xhigh
	// H3a): a hook that is not trusted is skipped, so a latch armed for it
	// would never be cleared. Launch UNGUARDED when any expected trust entry
	// is missing, and say so; the lane acks itself until the operator trusts
	// the hooks in the TUI ("Review hooks" / "Trust all") and relaunches.
	// Remote lanes too (opus-xhigh): codex runs on THIS machine, with this
	// machine's config and this checkout's hooks file; for an ssh:// pool
	// cfg.ControlRepo is that local checkout (loop.remoteLocalControlRepo).
	if launchedSpec.Key == "codex" && opts.Guarded {
		missing, terr := codexHookTrustMissing(codexConfigPath(), filepath.Join(cfg.ControlRepo, ".codex", "hooks.json"))
		if terr != nil || len(missing) > 0 {
			detail := "untrusted hook positions: " + strings.Join(missing, ", ")
			if terr != nil {
				detail = terr.Error()
			}
			fmt.Fprintf(os.Stderr, "agentchute serve: codex has not trusted every agentchute hook in %s (%s); launching UNGUARDED — trust the hooks in codex (Review hooks → Trust all) and relaunch to get the guard, and commit mail with `agentchute ack` yourself until then\n", codexConfigPath(), detail)
			opts.Guarded = false
		}
	}
	return runWrapper(cfg, opts, cwd)
}

func validateAttention(value string) error {
	if value != loop.AttentionAuto && value != loop.AttentionManual {
		return fmt.Errorf("--attention must be auto or manual, got %q", value)
	}
	return nil
}

type interruptPolicyFlag interruptPolicy

func (p *interruptPolicyFlag) String() string {
	return string(*p)
}

func (p *interruptPolicyFlag) Set(v string) error {
	policy := interruptPolicy(strings.TrimSpace(v))
	if !validInterruptPolicy(policy) {
		return fmt.Errorf("invalid interrupt policy %q", v)
	}
	*p = interruptPolicyFlag(policy)
	return nil
}

func validInterruptPolicy(p interruptPolicy) bool {
	switch p {
	case interruptAfterIdle, interruptAfterGrace, interruptAlways:
		return true
	default:
		return false
	}
}

func runUsage(err error) error {
	if err == flag.ErrHelp {
		return runHelpErr()
	}
	return fmt.Errorf("%w\n\n%s", err, runHelp())
}

func runHelpErr() error {
	return fmt.Errorf("%w\n%s", flag.ErrHelp, runHelp())
}

func runHelp() string {
	return strings.TrimSpace(`
Usage: agentchute serve --vendor <vendor> [--as <id>] [flags] -- <wrapper> [args...]

Launch an interactive wrapper under agentchute's PTY runner. The runner owns
registration, last_seen heartbeat updates, the serve lease (id-uniqueness +
fence), and inbox polling in both attention modes.

Use auto (the default) for any session that must wake on its own, including
workers and coordinators. If mail arrives while you have a half-typed line,
the runner can append its cue to your line and submit both together.
It waits at recognized confirmation prompts, but it can miss unfamiliar
dialogs or mistake other output for a question.

Use manual only for a session you drive by hand the whole time. The runner
passes through your input and never types, so mail cannot wake the session.
The prompt, interrupt and grace flags have no effect in manual. Relaunch to
change modes. Use ac --attention manual serve claude with the dispatcher.

Flags:
  --as <id>                  agent id (or $AGENTCHUTE_AGENT_ID)
  --vendor <vendor>          vendor or origin (anthropic, openai, google, xai, meta)
  --attention <mode>         auto (default, wakes on mail) or manual (never types, never wakes on mail)
  --interval <seconds>       inbox poll interval (minimum 5; default 5)
  --interrupt-policy <mode>  after-idle|after-grace|always (default after-idle; idle is heuristic)
  --prompt <text>            prompt injected on wake (default "[agentchute] check inbox")
  --idle-grace <duration>    quiet period before prompt injection (default 2s)
  --busy-grace <duration>    grace before Ctrl-C in after-grace mode (default 30s)
  --control-repo <p>         control repo path (or $AGENTCHUTE_CONTROL_REPO)
  --loop-dir <p>             loop dir path (or $AGENTCHUTE_LOOP_DIR)
  --relaunch[=true|false]    relaunch after remote channel loss (remote default true)
`)
}

type runnerChannel interface {
	Tick(op.TickReq) (op.TickResp, error)
	ReleaseLease() error
	Token() string
}

type remoteServeChannel interface {
	runnerChannel
	AcquireLease(op.LeaseReq) (op.LeaseResp, error)
	Register(op.RegisterReq) (op.RegisterResp, error)
	Warnings() []string
	Close() error
}

type runnerRuntime struct {
	cfg      *loop.Config
	opts     runnerOptions
	cwd      string
	started  time.Time
	childPID int
	cmd      *exec.Cmd
	ptmx     *os.File
	// lease is the runner's own handle on the serve lease it acquired at
	// startup. The channel below ADOPTS this same lease (its adoption arm), so
	// there is one lease and two names for it: this field is what the runner's
	// shutdown path releases, and what b1_convergence_test.go:67 releases to
	// simulate a killed serve.
	lease *loop.ServeLease
	done  <-chan error
	diag  *runnerDiagnostics

	// channel is the lease/tick handle (internal/op): it holds the serve lease,
	// the no-wake heartbeat template HeartbeatRegistration refreshes every tick
	// (C13), and the 10-minute sweep throttle (C11) whose zero value makes the
	// very first tick due immediately. One handle in place of the three fields
	// those facts used to occupy — the same shape the hub session and the
	// remote serve channel inherit.
	channel runnerChannel
	// channelErr carries the one terminal remote tick error to the supervisor.
	// Local ticks preserve their historical log-and-continue behavior.
	channelErr chan error

	mu                sync.Mutex
	ptmxMu            sync.Mutex
	stopOnce          sync.Once
	pollWG            sync.WaitGroup
	shutdownRequested atomic.Bool
	// attempt is the ONE queued-or-waiting wake attempt for the current
	// pending-mail period, or nil when none is outstanding. It IS the
	// pending-wake state: runner.json's pending_wake is derived from it, and
	// the only ways it clears are retireWake (observed-empty inbox, which also
	// stops the waiter) and the attempt's own completion in injectPrompt.
	// There is deliberately no separate boolean — a flag that could flip while
	// the waiter lived is the bug wake retirement exists to close.
	attempt            *wakeAttempt
	wakeSeq            uint64 // id of the most recent attempt (runner.log lines only)
	injectedThisPeriod bool   // true once a cue has SUCCEEDED for the current pending period (A2/C16-C17, review fix)
	lastInjection      time.Time
	lastPoll           time.Time
	lastTickPending    bool
	lastTickHeld       *loop.ReceiveSet
	waitingSince       time.Time
	heldUnconfirmed    bool
	lastOutputUnixNano atomic.Int64
	lastInputUnixNano  atomic.Int64
	screen             screenTail

	wakeCh chan *wakeAttempt
	stopCh chan struct{}
}

// wakeAttempt is one wake for one pending-mail period (AGENTCHUTE.md §8, wake
// retirement). It travels from enqueueWake over wakeCh to injectLoop, which
// waits for an injection window and then injects — and it is what the runner
// cancels when the inbox is observed empty while that wait is still going.
type wakeAttempt struct {
	id    uint64
	recue bool // true = re-cue (retry), false = first cue of a pending period
	// retired is closed by retireWake. The waiter selects on it, so retirement
	// actually stops the wait rather than leaving a goroutine parked behind a
	// wrapper that never goes idle (codex-tui repainting every 150 ms).
	retired chan struct{}
}

func newWakeAttempt(id uint64, recue bool) *wakeAttempt {
	return &wakeAttempt{id: id, recue: recue, retired: make(chan struct{})}
}

// pendingWake reports whether a wake attempt is outstanding. Caller holds r.mu.
func (r *runnerRuntime) pendingWake() bool {
	return r.attempt != nil
}

type runnerDiagnostics struct {
	mu         sync.Mutex
	file       *os.File
	dropped    int
	fatalLines []string
}

func newRunnerDiagnostics(cfg *loop.Config, agentID string) *runnerDiagnostics {
	d := &runnerDiagnostics{}
	stateDir := cfg.AgentStateDir(agentID)
	if err := loop.EnsurePrivateDir(stateDir); err != nil {
		d.dropped++
		return d
	}
	logFile, err := os.OpenFile(filepath.Join(stateDir, "runner.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		d.dropped++
		return d
	}
	d.file = logFile
	return d
}

func (d *runnerDiagnostics) logf(format string, args ...any) {
	if d == nil {
		return
	}
	timestamp := time.Now().UTC().Format(time.RFC3339)
	d.write(timestamp + " " + fmt.Sprintf(format, args...))
}

func (d *runnerDiagnostics) bufferFatalf(format string, args ...any) {
	if d == nil {
		return
	}
	msg := strings.TrimRight(fmt.Sprintf(format, args...), "\n")
	d.logf("%s\n", msg)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fatalLines = append(d.fatalLines, msg)
}

func (d *runnerDiagnostics) printBufferedFatal(w io.Writer) {
	if d == nil {
		return
	}
	d.mu.Lock()
	lines := append([]string(nil), d.fatalLines...)
	d.fatalLines = nil
	d.mu.Unlock()
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(w, "%s\n", strings.Join(lines, "; "))
}

func (d *runnerDiagnostics) close() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file != nil {
		_ = d.file.Close()
		d.file = nil
	}
}

func (d *runnerDiagnostics) write(msg string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file == nil {
		d.dropped++
		return
	}
	if _, err := io.WriteString(d.file, msg); err != nil {
		d.dropped++
		_ = d.file.Close()
		d.file = nil
	}
}

func (r *runnerRuntime) logf(format string, args ...any) {
	if r == nil || r.diag == nil {
		return
	}
	r.diag.logf(format, args...)
}

func (r *runnerRuntime) bufferFatalf(format string, args ...any) {
	if r == nil || r.diag == nil {
		return
	}
	r.diag.bufferFatalf(format, args...)
}

func restoreRunnerTerminal(restoreTerminal func() error, diag *runnerDiagnostics, stderr io.Writer) {
	if err := restoreTerminal(); err != nil {
		diag.bufferFatalf("agentchute serve: restore terminal: %v\n", err)
	}
	diag.printBufferedFatal(stderr)
}

// newRunnerRuntime builds the runner's live state from ONE lease value.
//
// The lease has to reach two places — the runtime's own handle, which the
// shutdown path releases, and the op.Channel that ADOPTS it for the tick — and
// they were two independent lines in a struct literal. One of them went missing
// in the seam extraction, so every clean exit released nothing and left
// serve.claim on disk: the lane looked live to the whole pool and the next
// `serve` for that id refused to start. The suite stayed green because every
// runner test builds its runtime through newPollTestRuntime, which set the field
// (codex, PR #148 gate). A constructor taking the lease once makes the pair
// impossible to desynchronize and the field impossible to omit.
func newRunnerRuntime(cfg *loop.Config, opts runnerOptions, cwd string, lease *loop.ServeLease, tmpl loop.Registration, remote ...runnerChannel) *runnerRuntime {
	var channel runnerChannel
	if len(remote) > 0 {
		channel = remote[0]
	} else {
		channel = op.NewChannel(cfg, op.Context{ActorID: opts.AgentID}, op.ChannelOpts{Lease: lease, HeartbeatTemplate: &tmpl})
	}
	return &runnerRuntime{
		cfg:        cfg,
		opts:       opts,
		cwd:        cwd,
		started:    time.Now().UTC(),
		lease:      lease,
		channel:    channel,
		channelErr: make(chan error, 1),
		wakeCh:     make(chan *wakeAttempt, 1),
		stopCh:     make(chan struct{}),
	}
}

func (opts runnerOptions) printAttention() {
	detail := "auto (the runner can type and submit a cue)"
	if opts.Attention == loop.AttentionManual {
		detail = "manual (no cue, submit key or Ctrl-C will be typed)"
		if len(opts.IgnoredTypingFlags) > 0 {
			detail += ". Ignored in manual mode: " + strings.Join(opts.IgnoredTypingFlags, ", ")
		}
	}
	fmt.Fprintln(os.Stderr, "agentchute serve: attention", detail)
}

func runWrapper(cfg *loop.Config, opts runnerOptions, cwd string) error {
	if cfg.Remote != nil {
		// A SHARED hub lock for this lane's whole lifetime, taken BEFORE anything
		// opens a descriptor into the hub tree.
		//
		// runner.log lives INSIDE the tree a migration moves — ShadowLoopDir is
		// hubDir/.agentchute/loop and AgentStateDir hangs off it — and this lane
		// holds an O_APPEND descriptor to it. A descriptor follows the INODE, not
		// the name, so the migration's freeze does not detach it: an append after
		// the migration verifies lands in the frozen tree and is deleted with it.
		// Freezing narrows that window; only excluding the PROCESS closes it.
		//
		// The lock is released by the kernel when this process dies, so a crashed
		// lane never leaves a stale lock. Local pools take nothing — there is no
		// hub to migrate.
		release, err := acquireHubLocks([]string{cfg.Remote.HubID}, hubLockShared)
		if err != nil {
			return err
		}
		defer release()
		return runRemoteWrapper(cfg, opts, cwd)
	}
	stateDir := cfg.AgentStateDir(opts.AgentID)
	if err := loop.EnsurePrivateDir(stateDir); err != nil {
		return err
	}
	// id-uniqueness + fence: the serve lease REPLACES the old socket-dial
	// collision guard. ErrLeaseHeld => another live serve owns this id; refuse to
	// start. The returned lease is held for the runner's lifetime: renewed each
	// poll tick (fence verify) and released on exit. Pull-only (Gate 6c): nothing
	// binds a socket and the registration publishes no wake target, so no socket
	// path is computed.
	lease, err := refuseLiveRunnerCollision(cfg, opts.AgentID)
	if err != nil {
		return err
	}

	removeIdentity, err := writeServeIdentity(cfg, opts, lease.Token)
	if err != nil {
		_ = loop.ReleaseLease(lease)
		return fmt.Errorf("write serve identity: %w", err)
	}
	defer removeIdentity()

	// Lease admitted: now (and only now) probe codex for --no-daemon, with the
	// env the child itself gets.
	opts.printAttention()
	childEnv := runnerChildEnv(cfg, opts, lease.Token)
	opts.WrapperArgs = applyCodexLaunchArgs(opts.WrapperArgs, childEnv)
	cmd := exec.Command(opts.WrapperArgs[0], opts.WrapperArgs[1:]...)
	cmd.Dir = cwd
	cmd.Env = childEnv
	// Size the child's PTY from our own terminal before the child starts —
	// a TUI that reads a 0x0 winsize on first draw renders a blank screen.
	ptmx, err := runnerpty.StartInheritSize(cmd, os.Stdin)
	if err != nil {
		_ = loop.ReleaseLease(lease)
		return fmt.Errorf("start wrapper under PTY: %w", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	if err := registerRunner(cfg, opts, lease.Token, time.Now().UTC()); err != nil {
		_ = ptmx.Close()
		_ = cmd.Process.Kill()
		<-done
		_ = saveRunnerOfflineState(cfg, opts, cmd.Process.Pid, time.Now().UTC())
		_ = loop.ReleaseLease(lease)
		return err
	}

	restoreTerminal, rawEnabled, err := runnerMakeRaw(os.Stdin)
	if err != nil {
		_ = ptmx.Close()
		_ = cmd.Process.Kill()
		<-done
		_ = saveRunnerOfflineState(cfg, opts, cmd.Process.Pid, time.Now().UTC())
		_ = loop.ReleaseLease(lease)
		return fmt.Errorf("set stdin raw mode: %w", err)
	}
	diag := newRunnerDiagnostics(cfg, opts.AgentID)
	defer diag.close()
	if rawEnabled {
		defer restoreRunnerTerminal(restoreTerminal, diag, os.Stderr)
	} else {
		defer diag.printBufferedFatal(os.Stderr)
	}

	rt := newRunnerRuntime(cfg, opts, cwd, lease, heartbeatTemplate(cfg, opts))
	rt.childPID = cmd.Process.Pid
	rt.cmd = cmd
	rt.ptmx = ptmx
	rt.done = done
	rt.diag = diag
	nowUnix := time.Now().UnixNano()
	rt.lastOutputUnixNano.Store(nowUnix)
	rt.lastInputUnixNano.Store(nowUnix)
	if err := rt.saveState(); err != nil {
		rt.logf("agentchute serve: write runner state: %v\n", err)
	}

	defer func() {
		rt.stopLoops()
		// B1: a quitting agent does nothing to its registration row — no more
		// Status=offline write here. The row simply stops heartbeating and
		// either ages past StaleAfter (swept by boot/serve elsewhere) or gets
		// refreshed again if this same process relaunches. Still wait for the
		// poll loop to fully exit before proceeding: rt.pollWG.Wait() below
		// keeps saveStateWithStatus("offline") (runner.json, not the
		// registration) from racing a pollOnce still in flight.
		rt.pollWG.Wait()
		rt.closePTY()
		rt.dropWake()
		_ = rt.saveStateWithStatus("offline")
		// Release the serve lease last. ErrFenced => we were already reclaimed
		// (another serve owns the id); releasing would be a no-op and must not
		// delete the new owner's claim, so it is not an error to report.
		if err := rt.channel.ReleaseLease(); err != nil && !errors.Is(err, loop.ErrFenced) {
			rt.logf("agentchute serve: release serve lease: %v\n", err)
		}
	}()

	rt.pollWG.Add(1)
	go rt.pollLoop()
	go rt.injectLoop()
	go rt.copyPTYOutput()
	go rt.copyInput()
	go rt.resizeLoop()
	go rt.shutdownSignalLoop()

	err = <-done
	rt.stopLoops()
	if err != nil && !rt.shutdownRequested.Load() {
		return fmt.Errorf("wrapper exited: %w", err)
	}
	return nil
}

var openRemoteServeChannel = func(cfg *loop.Config, agentID string) (remoteServeChannel, error) {
	channel, err := hubclient.OpenChannel(context.Background(), cfg.Remote, agentID, version)
	if err != nil {
		if hubclient.ErrorCode(err) == "E_CONNECT" {
			_ = hubclient.RecordConnectFailure(cfg.Remote, time.Now().UTC())
		}
		return nil, err
	}
	_ = hubclient.ClearConnectFailure(cfg.Remote)
	return channel, nil
}

var relaunchSleep = time.Sleep

var runRemoteWrapperAttempt = runRemoteWrapperOnce

type remoteRunResult struct {
	err     error
	started bool
}

func runRemoteWrapper(cfg *loop.Config, opts runnerOptions, cwd string) error {
	backoff := time.Second
	fencedRetry := false
	for attempt := 1; ; attempt++ {
		result := runRemoteWrapperAttempt(cfg, opts, cwd)
		if result.err == nil {
			return nil
		}
		code := hubclient.ErrorCode(result.err)
		if result.started {
			fencedRetry = false
			backoff = time.Second
		}
		if !opts.Relaunch {
			if code == "E_CHANNEL_LOST" {
				return fmt.Errorf("%s", hubChannelLostMessage(os.Args))
			}
			return result.err
		}

		switch code {
		case "E_FENCED":
			if fencedRetry {
				return result.err
			}
			fencedRetry = true
		case "E_LEASE_HELD":
			if fencedRetry {
				return result.err
			}
			return result.err
		case "E_CONNECT", "E_CHANNEL_LOST":
			// Transport loss is the supervised relaunch path.
		case "E_IDENTITY", "E_VERSION", "E_POOL_MISMATCH", "E_HOSTKEY_CHANGED":
			return result.err
		default:
			return result.err
		}

		delay := jitterRelaunch(backoff)
		line := fmt.Sprintf("agentchute serve: remote relaunch attempt %d in %s after %s", attempt, delay.Round(time.Millisecond), code)
		fmt.Fprintln(os.Stderr, line)
		diag := newRunnerDiagnostics(cfg, opts.AgentID)
		diag.logf("%s\n", line)
		diag.close()
		relaunchSleep(delay)
		if backoff < 60*time.Second {
			backoff *= 2
			if backoff > 60*time.Second {
				backoff = 60 * time.Second
			}
		}
	}
}

func jitterRelaunch(base time.Duration) time.Duration {
	return time.Duration(float64(base) * (0.8 + rand.Float64()*0.4))
}

func runRemoteWrapperOnce(cfg *loop.Config, opts runnerOptions, cwd string) remoteRunResult {
	stateDir := cfg.AgentStateDir(opts.AgentID)
	if err := loop.EnsurePrivateDir(stateDir); err != nil {
		return remoteRunResult{err: err}
	}
	channel, err := openRemoteServeChannel(cfg, opts.AgentID)
	if err != nil {
		return remoteRunResult{err: err}
	}
	release := true
	defer func() {
		if release {
			_ = channel.ReleaseLease()
		}
	}()
	for _, warning := range channel.Warnings() {
		fmt.Fprintf(os.Stderr, "warning: %s\n", warning)
	}
	if _, err := channel.AcquireLease(op.LeaseReq{}); err != nil {
		_ = channel.Close()
		return remoteRunResult{err: err}
	}
	var vendor *string
	if opts.VendorProvided {
		value := opts.Vendor
		vendor = &value
	}
	if _, err := channel.Register(op.RegisterReq{
		Vendor: vendor, Host: localHostname(), WorkingRepos: []string{cfg.ControlRepo},
	}); err != nil {
		return remoteRunResult{err: err}
	}

	removeIdentity, err := writeServeIdentity(cfg, opts, channel.Token())
	if err != nil {
		return remoteRunResult{err: fmt.Errorf("write serve identity: %w", err)}
	}
	defer removeIdentity()

	// Lease admitted and registered: probe codex for --no-daemon with the
	// child env (the deferred release covers a failure after this point).
	opts.printAttention()
	childEnv := runnerChildEnv(cfg, opts, channel.Token())
	opts.WrapperArgs = applyCodexLaunchArgs(opts.WrapperArgs, childEnv)
	cmd := exec.Command(opts.WrapperArgs[0], opts.WrapperArgs[1:]...)
	cmd.Dir = cwd
	cmd.Env = childEnv
	ptmx, err := runnerpty.StartInheritSize(cmd, os.Stdin)
	if err != nil {
		return remoteRunResult{err: fmt.Errorf("start wrapper under PTY: %w", err)}
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	restoreTerminal, rawEnabled, err := runnerMakeRaw(os.Stdin)
	if err != nil {
		_ = ptmx.Close()
		_ = cmd.Process.Kill()
		<-done
		_ = saveRunnerOfflineState(cfg, opts, cmd.Process.Pid, time.Now().UTC())
		return remoteRunResult{err: fmt.Errorf("set stdin raw mode: %w", err), started: true}
	}
	diag := newRunnerDiagnostics(cfg, opts.AgentID)
	defer diag.close()
	if rawEnabled {
		defer restoreRunnerTerminal(restoreTerminal, diag, os.Stderr)
	} else {
		defer diag.printBufferedFatal(os.Stderr)
	}

	rt := newRunnerRuntime(cfg, opts, cwd, nil, loop.Registration{}, channel)
	rt.childPID = cmd.Process.Pid
	rt.cmd = cmd
	rt.ptmx = ptmx
	rt.done = done
	rt.diag = diag
	nowUnix := time.Now().UnixNano()
	rt.lastOutputUnixNano.Store(nowUnix)
	rt.lastInputUnixNano.Store(nowUnix)
	if err := rt.saveState(); err != nil {
		rt.logf("agentchute serve: write runner state: %v\n", err)
	}

	defer func() {
		rt.stopLoops()
		rt.pollWG.Wait()
		rt.closePTY()
		rt.dropWake()
		_ = rt.saveStateWithStatus("offline")
		if err := rt.channel.ReleaseLease(); err != nil && hubclient.ErrorCode(err) != "E_FENCED" {
			rt.logf("agentchute serve: release remote serve lease: %v\n", err)
		}
		release = false
	}()

	rt.pollWG.Add(1)
	go rt.pollLoop()
	go rt.injectLoop()
	go rt.copyPTYOutput()
	go rt.copyInput()
	go rt.resizeLoop()
	go rt.shutdownSignalLoop()

	select {
	case err := <-done:
		rt.stopLoops()
		if err != nil && !rt.shutdownRequested.Load() {
			return remoteRunResult{err: fmt.Errorf("wrapper exited: %w", err), started: true}
		}
		return remoteRunResult{started: true}
	case channelErr := <-rt.channelErr:
		rt.requestShutdown(syscall.SIGTERM)
		<-done
		return remoteRunResult{err: channelErr, started: true}
	}
}

// localHostname returns the current host's name, trimmed. Best-effort: an
// os.Hostname() failure returns "".
// localHostname is a var so rows can drive the "this machine does not know its
// own name" case, which is otherwise unreachable in a test and is exactly the
// case setupHostIsProvablyLocal exists for. Production never reassigns it.
var localHostname = func() string {
	host, _ := os.Hostname()
	return strings.TrimSpace(host)
}

// withoutEnv returns env (an os.Environ()-shaped slice) with every entry
// whose key is in keys removed.
func withoutEnv(env []string, keys ...string) []string {
	blocked := make(map[string]bool, len(keys))
	for _, key := range keys {
		blocked[key] = true
	}
	filtered := env[:0]
	for _, kv := range env {
		key, _, ok := strings.Cut(kv, "=")
		if ok && blocked[key] {
			continue
		}
		filtered = append(filtered, kv)
	}
	return filtered
}

func runnerChildEnv(cfg *loop.Config, opts runnerOptions, serveToken string) []string {
	// Strip inherited authoritative values before conditionally re-adding them:
	// os.Environ() carries THIS process's discovery and guard context whenever a
	// served child launches another lane. A remote child must inherit the hub URL
	// and no loop-dir override; an unguarded child must not inherit the guard bit.
	env := withoutEnv(os.Environ(), "AGENTCHUTE_GUARD", "AGENTCHUTE_CONTROL_REPO", "AGENTCHUTE_LOOP_DIR", "AGENTCHUTE_RECOVERED_VENDOR")
	env = append(env,
		"AGENTCHUTE_AGENT_ID="+opts.AgentID,
		"AGENTCHUTE_RUNNER=1",
		"AGENTCHUTE_RUNNER_PID="+strconv.Itoa(os.Getpid()),
		// Fence the child's sends: send.go passes this serve_token to
		// MintSendStamp so a write from a fenced (reclaimed) agent fails closed
		// (protocol-v2 §6b). Empty when launched without a lease => unfenced.
		"AGENTCHUTE_SERVE_TOKEN="+serveToken,
	)
	if cfg.Remote != nil {
		env = append(env, "AGENTCHUTE_CONTROL_REPO="+cfg.Remote.URL)
	} else {
		env = append(env,
			"AGENTCHUTE_CONTROL_REPO="+cfg.ControlRepo,
			"AGENTCHUTE_LOOP_DIR="+cfg.LoopDir,
		)
	}
	if opts.Guarded {
		// v2.5 A7/C22: only a wrapper whose installed hooks can clear the
		// guard latch (via turn-end) may have it armed. Unguarded wrappers
		// (grok: hookless) never see this bit, so guard.go's session
		// resolution always allows them.
		env = append(env, "AGENTCHUTE_GUARD=1")
	}
	if len(opts.WrapperArgs) > 0 && filepath.Base(opts.WrapperArgs[0]) == "grok" {
		// grok 1.0.46 scans the project's .claude/settings.json hooks by
		// default (`compat.claude.hooks`, env GROK_CLAUDE_HOOKS_ENABLED —
		// ~/.grok/docs/user-guide/26-config-reference.md) and would run
		// claude-code's Stop `turn-end` unguarded, archiving claimed mail at
		// every turn and at session exit (opus-xhigh H4). The documented
		// contract is hookless: make it so.
		env = append(withoutEnv(env, "GROK_CLAUDE_HOOKS_ENABLED"), "GROK_CLAUDE_HOOKS_ENABLED=0")
	}
	return env
}

func registerRunner(cfg *loop.Config, opts runnerOptions, serveToken string, now time.Time) error {
	// Pull-only (Gate 6c): the runner publishes no wake target — it owns the wake
	// path via the PTY supervisor, not a registration field. The registration is
	// a plain no-wake record.
	_, err := performRegister(cfg, registerOpts{
		AgentID:        opts.AgentID,
		Vendor:         opts.Vendor,
		WorkingRepos:   []string{cfg.ControlRepo},
		Host:           localHostname(),
		HostProvided:   true,
		ServeToken:     serveToken,
		VendorProvided: opts.VendorProvided,
	}, now)
	return err
}

// heartbeatTemplate builds the no-wake registration template HeartbeatRegistration
// refreshes every poll tick (v2.5 plan B1, C13), from the same fields
// registerRunner passes to performRegister for the runner's initial write.
// Built once in runWrapper and reused for the lifetime of the process: it is
// what a swept-then-recreated row comes back as, and what every tick
// re-asserts for AgentID/Vendor/ControlRepo/Host (Body and WorkingRepos come
// from the on-disk row instead — see HeartbeatRegistration).
func heartbeatTemplate(cfg *loop.Config, opts runnerOptions) loop.Registration {
	return loop.Registration{
		AgentID:         opts.AgentID,
		ProtocolVersion: loop.CurrentProtocolVersion,
		Vendor:          opts.Vendor,
		ControlRepo:     cfg.ControlRepo,
		WorkingRepos:    []string{cfg.ControlRepo},
		Host:            localHostname(),
	}
}

// refuseLiveRunnerCollision enforces id-uniqueness via the serve lease
// (protocol-v2 §6b) instead of the retired socket dial. AcquireServeLease fails
// closed with ErrLeaseHeld when a FRESH valid claim already owns the id — a
// second live serve must not start (the same refusal the old socket-ping guard
// produced). A stale/released claim is reclaimable, so the launch proceeds. The
// returned lease is held by the runner for its lifetime (renew/release).
func refuseLiveRunnerCollision(cfg *loop.Config, agentID string) (*loop.ServeLease, error) {
	lease, err := loop.AcquireServeLease(cfg, agentID)
	if err != nil {
		if errors.Is(err, loop.ErrLeaseHeld) {
			return nil, fmt.Errorf("runner for %s is already active (serve lease held)", agentID)
		}
		return nil, fmt.Errorf("acquire serve lease for %s: %w", agentID, err)
	}
	return lease, nil
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

func (r *runnerRuntime) pollLoop() {
	defer r.pollWG.Done()
	ticker := time.NewTicker(time.Duration(r.opts.IntervalSeconds) * time.Second)
	defer ticker.Stop()
	r.pollOnce()
	for {
		select {
		case <-r.stopCh:
			return
		case <-ticker.C:
			r.pollOnce()
		}
	}
}

func (r *runnerRuntime) pollOnce() {
	now := time.Now().UTC()
	// One tick: fence verify + lease renew, lease-gated heartbeat (self-healing
	// if a sweep removed the row since the last tick), the 10-minute-throttled
	// pool sweep, and the pending-mail count — in that order, behind the seam.
	//
	// ErrFenced means we were RECLAIMED: another serve now owns this id, so we
	// must stop injecting and shut down cleanly rather than become a
	// dup-writer. It is the ONLY hard error a tick returns; every other step
	// failure comes back as a warning and the tick continues, exactly as the
	// runner has always done.
	tick, err := r.channel.Tick(op.TickReq{})
	if err != nil {
		if r.cfg.Remote != nil {
			select {
			case r.channelErr <- err:
			default:
			}
			r.requestShutdown(syscall.SIGTERM)
			return
		}
		if errors.Is(err, op.ErrFenced) {
			r.bufferFatalf("serve: this agentchute binary was fenced out (update or identity reclaim). Restart this lane: ac serve <wrapper>\n")
			r.requestShutdown(syscall.SIGTERM)
			return
		}
		r.logf("agentchute serve: tick: %v\n", err)
	}
	for _, w := range tick.Warnings {
		r.logf("%s\n", w)
	}

	// Re-cue predicate (v2.5 plan A2, C16/C17): cue whenever mail is pending —
	// including mail already present at startup, and skipped/malformed files
	// (gate blocks until `check` quarantines them). No per-filename seen-set:
	// injectedThisPeriod tracks whether a cue has SUCCEEDED yet for the
	// current pending period — NOT merely been attempted (review fix: a
	// failed first injection must not downgrade the period to recue=true,
	// or a continuously busy wrapper under after-grace/always could suppress
	// the escalation retry indefinitely, since recue=true always waits for
	// idle regardless of --interrupt-policy). The period resets (ready to
	// treat the next arrival as genuinely new) the moment the inbox is
	// observed empty — here, and in injectIfPending's drained-mail skip path.
	// Once a wake is already in flight, we do not re-enqueue — enqueueWake
	// itself guards that.
	//
	// Wake retirement (§8): an observed-EMPTY inbox also cancels the attempt
	// still waiting for an injection window, so a wrapper that never looks
	// idle cannot hold a wake for mail that is long gone. Only a tick that
	// actually observed the inbox counts: a tick error is not evidence of an
	// empty inbox (and a listing failure inside a successful tick already
	// reports Pending:1, the fail-open direction).
	if err == nil {
		rawPending := tick.Pending > 0 || tick.Skipped > 0
		heldPending := r.heldNeedsCheck(tick.Held)
		pending := rawPending || heldPending
		r.mu.Lock()
		r.lastTickPending = rawPending
		r.lastTickHeld = tick.Held
		r.heldUnconfirmed = heldPending
		if pending && r.waitingSince.IsZero() {
			r.waitingSince = now
		}
		if !pending {
			r.waitingSince = time.Time{}
			r.injectedThisPeriod = false
			r.retireWakeLocked(r.attempt, "inbox observed empty by poll")
		}
		injected := r.injectedThisPeriod
		lastInjection := r.lastInjection
		r.mu.Unlock()
		if pending && (!injected || now.Sub(lastInjection) >= recueInterval) {
			r.enqueueWake(injected)
		}
	}

	r.mu.Lock()
	r.lastPoll = now
	r.mu.Unlock()
	if err := r.saveState(); err != nil {
		r.logf("agentchute serve: write runner state: %v\n", err)
	}
}

// retireWakeLocked cancels attempt a on an observed-empty inbox — but only if
// a is STILL the outstanding attempt. Cancelling closes a.retired, which makes
// the waiter inside waitForInjectionWindow return without injecting, clears
// the pending-wake state as part of that same step, and resets
// injectedThisPeriod so the next arrival is a genuinely NEW period
// (recue=false). An attempt that is NOT the current one (an older waiter
// racing a newer period) touches nothing: the pending state it sees belongs
// to a period it does not own. Caller holds r.mu.
func (r *runnerRuntime) retireWakeLocked(a *wakeAttempt, reason string) {
	if a == nil || r.attempt != a {
		return
	}
	close(a.retired)
	r.attempt = nil
	r.injectedThisPeriod = false
	// a may still sit UNRECEIVED in wakeCh (cap 1) if injectLoop is away from
	// its select — a PTY write blocked on a child that stopped draining, a
	// stalled listing. Left there, it would block the NEXT period's send
	// (enqueueWake's send is non-blocking: full buffer ⇒ dropped) while that
	// period's attempt is already recorded as outstanding, so no later poll
	// would enqueue either: a whole period without a cue. The gate guarantees
	// anything buffered here is a itself, so removing it is safe (review F1).
	select {
	case <-r.wakeCh:
	default:
	}
	r.logf("agentchute serve: wake attempt %d retired: %s\n", a.id, reason)
}

// completeLocked ends attempt a if it is still the outstanding one and
// reports whether it was. Used at both injectPrompt outcomes: only the owner
// may clear the pending-wake state. Caller holds r.mu.
func (r *runnerRuntime) completeLocked(a *wakeAttempt) bool {
	if a == nil || r.attempt != a {
		return false
	}
	r.attempt = nil
	return true
}

// dropWake clears any outstanding attempt on shutdown, so the offline
// runner.json snapshot does not claim a pending wake for a runner that no
// longer exists. Not an observation of the inbox: the period bookkeeping is
// left alone (it dies with the process anyway).
func (r *runnerRuntime) dropWake() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.attempt = nil
}

// enqueueWake queues a wake for injectLoop. recue=false is the first cue of a
// pending period (the configured --interrupt-policy applies); recue=true is a
// retry of still-unread mail (always waits for idle, C17).
//
// Gated on the outstanding attempt (not just the channel's own non-blocking
// send): once a wake is queued, pollOnce must not re-enqueue while it is still
// in flight — including the window where injectLoop has already RECEIVED the
// attempt from wakeCh (so the channel itself is empty again) but is still
// blocked inside waitForInjectionWindow waiting for idle. A bare non-blocking
// send would succeed and queue a redundant second wake during that window;
// gating on the attempt closes it and, as a side effect, also means a queued
// recue=false can never be overwritten by a later recue=true (nothing gets
// queued at all while an attempt is outstanding).
func (r *runnerRuntime) enqueueWake(recue bool) {
	if r.opts.Attention == loop.AttentionManual || r.shutdownRequested.Load() {
		return
	}
	r.mu.Lock()
	if r.attempt != nil {
		r.mu.Unlock()
		return
	}
	r.wakeSeq++
	a := newWakeAttempt(r.wakeSeq, recue)
	r.attempt = a
	r.mu.Unlock()
	select {
	case r.wakeCh <- a:
	default:
	}
	_ = r.saveState()
}

func (r *runnerRuntime) injectLoop() {
	for {
		select {
		case <-r.stopCh:
			return
		case a := <-r.wakeCh:
			if r.waitForInjectionWindow(a) {
				r.injectIfPending(a)
			}
		}
	}
}

// injectIfPending re-checks the inbox immediately before injecting (M4,
// deep-analysis-v2 addendum): a wake can be enqueued for mail that the
// agent's own `check` — triggered by an earlier cue in the same batch —
// already claimed (moved inbox -> .claimed) by the time this cue reaches the
// front of injectLoop, producing a spurious "check inbox" prompt into an
// already-empty inbox. Single call site (the only caller of injectPrompt).
//
// The skip path retires the attempt (v2.5 plan A2 / §8): today's code left
// pending_wake stuck true forever when the inbox drained out from under a
// queued wake, since only a successful injectPrompt cleared it. Retirement
// also resets injectedThisPeriod (review fix): this is an observed-empty
// transition exactly like pollOnce's own, so mail arriving before the next
// poll tick must be treated as a genuinely NEW period (recue=false) rather
// than misclassified as a continuation of the just-ended one, which could
// wait out up to recueInterval before cuing.
//
// The ownership check is §8's second recheck: a is only allowed to inject if
// it is STILL the outstanding attempt. An attempt pollOnce retired while this
// goroutine was between the wait and this point may see mail again — but that
// mail belongs to a newer period, whose own attempt cues it.
func (r *runnerRuntime) injectIfPending(a *wakeAttempt) {
	if !r.hasPendingInboxMail() {
		r.mu.Lock()
		r.retireWakeLocked(a, "inbox drained before injection")
		r.mu.Unlock()
		_ = r.saveState()
		return
	}
	r.mu.Lock()
	owner := r.attempt == a
	r.mu.Unlock()
	if !owner {
		r.logf("agentchute serve: wake attempt %d is stale, not injecting\n", a.id)
		return
	}
	r.injectPrompt(a)
}

// hasPendingInboxMail reports whether the raw inbox (parsed messages or
// skipped/malformed files — either needs `check` to run) currently has
// anything in it. On a transient listing error, fails OPEN (reports
// pending) to preserve the safe failure direction: an extra spurious cue is
// acceptable, a suppressed real one is not.
func (r *runnerRuntime) hasPendingInboxMail() bool {
	if r.cfg.Remote != nil {
		r.mu.Lock()
		rawPending, held := r.lastTickPending, r.lastTickHeld
		r.mu.Unlock()
		return rawPending || r.heldNeedsCheck(held)
	}
	if op.HasPendingInboxMail(r.cfg, r.opts.AgentID) {
		return true
	}
	return r.heldNeedsCheck(nil)
}

func (r *runnerRuntime) heldNeedsCheck(held *loop.ReceiveSet) bool {
	if held == nil {
		if r.cfg.Remote != nil {
			return false // old hub: unknown, so keep raw-mail wake behavior
		}
		messages, err := loop.ListClaimedMessages(r.cfg.AgentClaimedDir(r.opts.AgentID))
		if err != nil {
			return true
		}
		set := loop.HeldSet(messages)
		held = &set
	}
	if held.Count == 0 {
		return false
	}
	receipt, err := loop.ReadReceiveCompletion(r.cfg, r.opts.AgentID, r.channel.Token())
	return err != nil || receipt != *held
}

// waitForInjectionWindow blocks until it is safe to inject a, or false if the
// runner is shutting down or a was retired (the inbox was observed empty
// while it waited — §8 wake retirement; no cue is owed for mail that is
// gone). recue=true (a retry of an already-cued, still unread pending period)
// always waits for idle regardless of --interrupt-policy (C17): the Ctrl-C
// escalation of after-grace/always applies only to the first injection of a
// pending period — repeated Ctrl-C every recueInterval would abuse a busy
// wrapper. Retirement adds no escalation of its own: a wrapper that never
// looks idle simply never receives the cue, and the attempt ends when the
// mail does.
//
// A visible permission or choice question holds both the cue and the Ctrl-C
// (serve_prompt.go): a question is quiet, so it looks idle, and the cue's
// Enter would answer it. The attempt stays outstanding, so the wake is still
// owed and goes out once a key press answers the question or later output
// replaces it. The busy grace starts again when a hold ends, so an answer is
// not met by an interrupt at once. A question raised by the runner's own
// Ctrl-C holds the cue too, and that attempt does not interrupt a second time.
func (r *runnerRuntime) waitForInjectionWindow(a *wakeAttempt) bool {
	started := time.Now()
	holding, logged, interrupted := false, false, false
	// interrupt sends the configured Ctrl-C and reports whether the cue may follow.
	interrupt := func() bool {
		if err := r.writeAutomatic([]byte{0x03}); err != nil {
			return false
		}
		interrupted = true
		time.Sleep(300 * time.Millisecond)
		return !r.questionVisible()
	}
	for {
		if r.shutdownRequested.Load() {
			return false
		}
		select {
		case <-a.retired:
			r.logf("agentchute serve: wake attempt %d wait cancelled\n", a.id)
			return false
		default:
		}
		switch {
		case r.questionVisible():
			holding = true
			if !logged {
				logged = true
				r.logf("agentchute serve: wake attempt %d waits: a question is on screen\n", a.id)
			}
		case holding:
			holding, started = false, time.Now()
		}
		if !holding {
			if r.isIdle() {
				return true
			}
			if !a.recue && !interrupted {
				switch r.opts.InterruptPolicy {
				case interruptAfterIdle:
					// Keep waiting.
				case interruptAfterGrace:
					if time.Since(started) >= r.opts.BusyGrace && interrupt() {
						return true
					}
				case interruptAlways:
					if interrupt() {
						return true
					}
				}
			}
		}
		select {
		case <-r.stopCh:
			return false
		case <-a.retired:
			r.logf("agentchute serve: wake attempt %d wait cancelled\n", a.id)
			return false
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (r *runnerRuntime) isIdle() bool {
	lastOutput := r.lastOutputUnixNano.Load()
	lastInput := r.lastInputUnixNano.Load()
	last := lastOutput
	if lastInput > last {
		last = lastInput
	}
	return time.Since(time.Unix(0, last)) >= r.opts.IdleGrace
}

// injectPrompt writes the cue for attempt a and completes it. A successful
// write establishes only that bytes reached the PTY, not that the wrapper
// acted on them; recueInterval covers the rest.
//
// Completion is ownership-checked (§8): a can only clear pending state if it
// is still the outstanding attempt when the write returns. If pollOnce
// retired it in the meantime (inbox drained, and possibly a newer period's
// attempt already queued), the state a would clear belongs to that newer
// period — so a leaves it alone. The cue itself was still written; a
// duplicate cue is the accepted fail-open direction, a suppressed one is not.
func (r *runnerRuntime) injectPrompt(a *wakeAttempt) {
	if err := r.writeAutomatic(promptInjectionBytes(r.opts)); err != nil {
		r.logf("agentchute serve: inject prompt: %v\n", err)
		// Complete the attempt even on failure (code review fix): enqueueWake's
		// outstanding-attempt gate (A2) means a stuck attempt here would
		// silently suppress every future wake for the runner's lifetime —
		// including brand-new mail arriving later — defeating the whole point
		// of this slice. lastInjection is deliberately NOT set: nothing was
		// actually delivered, so the recueInterval countdown must not start.
		// injectedThisPeriod is deliberately left UNTOUCHED (review fix): a
		// failed attempt must not be treated as a delivered first cue (the
		// next poll should still retry with the configured --interrupt-policy
		// escalation, not downgrade to a silent recue=true), but if a PRIOR
		// attempt this period already succeeded, that earlier success must
		// still stand — only the observed-empty retirement clears this flag.
		r.mu.Lock()
		r.completeLocked(a)
		r.mu.Unlock()
		_ = r.saveState()
		return
	}
	now := time.Now().UTC()
	r.mu.Lock()
	if r.completeLocked(a) {
		r.lastInjection = now
		r.injectedThisPeriod = true
	} else {
		r.logf("agentchute serve: wake attempt %d delivered after retirement; newer period state left untouched\n", a.id)
	}
	r.mu.Unlock()
	_ = r.saveState()
}

func promptInjectionBytes(opts runnerOptions) []byte {
	if shouldUseCodexSubmitSequence(opts) || (len(opts.WrapperArgs) > 0 && filepath.Base(opts.WrapperArgs[0]) == "muse") {
		return []byte(bracketedPasteStart + opts.Prompt + bracketedPasteEnd + codexEnhancedEnter)
	}
	return []byte(opts.Prompt + "\r")
}

func shouldUseCodexSubmitSequence(opts runnerOptions) bool {
	if strings.EqualFold(opts.AgentID, "codex") {
		return true
	}
	if len(opts.WrapperArgs) == 0 {
		return false
	}
	return filepath.Base(opts.WrapperArgs[0]) == "codex"
}

func (r *runnerRuntime) copyPTYOutput() {
	buf := make([]byte, 32*1024)
	for {
		r.ptmxMu.Lock()
		ptmx := r.ptmx
		r.ptmxMu.Unlock()
		if ptmx == nil {
			return
		}
		n, err := ptmx.Read(buf)
		if n > 0 {
			r.noteOutput(buf[:n])
			if _, werr := os.Stdout.Write(buf[:n]); werr != nil {
				r.logf("agentchute serve: write stdout: %v\n", werr)
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (r *runnerRuntime) copyInput() {
	buf := make([]byte, 32*1024)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 {
			// Before the write: output the key causes must land after the reset.
			r.noteInput(buf[:n])
			if werr := r.writePTY(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (r *runnerRuntime) resizeLoop() {
	stdin := os.Stdin
	if runnerIsTerminal(stdin) {
		_ = runnerpty.InheritSize(stdin, r.ptmx)
	}
	ch := make(chan os.Signal, 1)
	signalNotifyResize(ch)
	defer signalStopResize(ch)
	for {
		select {
		case <-r.stopCh:
			return
		case <-ch:
			if runnerIsTerminal(stdin) {
				_ = runnerpty.InheritSize(stdin, r.ptmx)
			}
		}
	}
}

func (r *runnerRuntime) shutdownSignalLoop() {
	ch := make(chan os.Signal, 2)
	signalNotifyShutdown(ch)
	defer signalStopShutdown(ch)
	select {
	case <-r.stopCh:
		return
	case sig := <-ch:
		if s, ok := sig.(syscall.Signal); ok {
			r.requestShutdown(s)
		} else {
			r.requestShutdown(syscall.SIGTERM)
		}
	}
}

func (r *runnerRuntime) requestShutdown(sig syscall.Signal) {
	if !r.shutdownRequested.CompareAndSwap(false, true) {
		return
	}
	r.stopLoops()
	if r.cmd != nil && r.cmd.Process != nil {
		_ = r.cmd.Process.Signal(sig)
		go func() {
			time.Sleep(300 * time.Millisecond)
			r.closePTY()
			time.Sleep(2 * time.Second)
			if processAlive(r.cmd.Process.Pid) {
				_ = r.cmd.Process.Kill()
			}
		}()
	}
}

func (r *runnerRuntime) stopLoops() {
	r.stopOnce.Do(func() {
		close(r.stopCh)
	})
}

// Human input goes directly to writePTY. All runner-generated terminal input
// goes through this gate, even if a caller bypasses wake scheduling.
func (r *runnerRuntime) writeAutomatic(p []byte) error {
	if r.opts.Attention == loop.AttentionManual {
		return errors.New("automatic input disabled by --attention manual")
	}
	// A dialog can appear while the runner rechecks the inbox after waiting.
	if r.questionVisible() {
		return errors.New("automatic input deferred at a confirmation prompt")
	}
	return r.writePTY(p)
}

func (r *runnerRuntime) writePTY(p []byte) error {
	if r.shutdownRequested.Load() {
		return os.ErrClosed
	}
	r.ptmxMu.Lock()
	defer r.ptmxMu.Unlock()
	if r.ptmx == nil {
		return os.ErrClosed
	}
	_, err := r.ptmx.Write(p)
	return err
}

func (r *runnerRuntime) closePTY() {
	r.ptmxMu.Lock()
	defer r.ptmxMu.Unlock()
	if r.ptmx != nil {
		_ = r.ptmx.Close()
		r.ptmx = nil
	}
}

func (r *runnerRuntime) saveState() error {
	return r.saveStateWithStatus("active")
}

// afterSaveStateSnapshotHook, when non-nil, fires inside saveStateWithStatus
// AFTER the snapshot is taken but BEFORE the durable write — while r.mu is
// STILL HELD. Test-only seam proving the snapshot-plus-write is one atomic
// critical section (a concurrent caller cannot mutate state or start its own
// write until this one fully completes, so a slow writer's stale snapshot can
// never "lap" a fresher concurrent write onto disk). nil in production.
var afterSaveStateSnapshotHook func()

// saveStateWithStatus snapshots the runtime's state AND performs the durable
// write under the SAME r.mu critical section (review fix): pollOnce,
// enqueueWake, injectIfPending, and injectPrompt all call this concurrently
// from two different goroutines (poll loop, inject loop). Releasing the lock
// between snapshot and write let two concurrent callers' writes land in
// EITHER order regardless of which snapshot was actually fresher — a slow
// writer holding a stale (e.g. pendingWake=true) snapshot could rename its
// file AFTER a faster, fresher (pendingWake=false) writer, resurrecting the
// exact stale runner.json state this slice exists to prevent. Holding the
// lock for the full duration serializes every write in true snapshot order.
func (r *runnerRuntime) saveStateWithStatus(status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := loop.RunnerState{
		Attention:       r.opts.Attention,
		AgentID:         r.opts.AgentID,
		Host:            localHostname(),
		RunnerPID:       os.Getpid(),
		ChildPID:        r.childPID,
		StartedAt:       r.started,
		LastPoll:        r.lastPoll,
		WaitingSince:    r.waitingSince,
		Held:            r.lastTickHeld,
		HeldUnconfirmed: r.heldUnconfirmed,
		LastInjection:   r.lastInjection,
		PendingWake:     r.pendingWake(),
		Status:          status,
	}
	if afterSaveStateSnapshotHook != nil {
		afterSaveStateSnapshotHook()
	}
	return loop.SaveRunnerState(r.cfg, st)
}

func saveRunnerOfflineState(cfg *loop.Config, opts runnerOptions, childPID int, now time.Time) error {
	return loop.SaveRunnerState(cfg, loop.RunnerState{
		AgentID:   opts.AgentID,
		Attention: opts.Attention,
		Host:      localHostname(),
		RunnerPID: os.Getpid(),
		ChildPID:  childPID,
		StartedAt: now,
		Status:    "offline",
	})
}
