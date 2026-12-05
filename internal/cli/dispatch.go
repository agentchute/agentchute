package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/agentchute/agentchute/internal/loop"
)

// commandHandlers is the single source of truth for agentchute's subcommands.
// main()'s top-level switch and the `ac` dispatcher both resolve commands here,
// so "is this a known command?" can never drift from "what runs it".
//
// Populated in init() rather than a var initializer: doctor's
// hook_content_sanity validates hook subcommand tokens against this map, so a
// static initializer would form an initialization cycle (commandHandlers →
// cmdDoctor → checkHookContentSanity → commandHandlers).
var commandHandlers map[string]func([]string) error

func init() {
	commandHandlers = map[string]func([]string) error{
		"init":         cmdInit,
		"prepare-pool": cmdPreparePool,
		"register":     cmdRegister,
		"boot":         cmdBoot,
		"gate":         cmdGate,
		"send":         cmdSend,
		"check":        cmdCheck,
		"ack":          cmdAck,
		"pending":      cmdPending,
		"serve":        cmdServe,
		"setup":        cmdSetup,
		"update":       cmdUpdate,
		"self-check":   cmdSelfCheck,
		"identity":     cmdIdentity,
		"shims":        cmdShims,
		"status":       cmdStatus,
		"doctor":       cmdDoctor,
		"hooks":        cmdHooks,
		"clean":        cmdClean,
		"guard":        cmdGuard,
		"hub":          cmdHub,
		"turn-end":     cmdTurnEnd,
	}
}

// globalValueFlags are the leading flags the `ac` dispatcher accepts BEFORE the
// subcommand and forwards to it; each consumes the following token as its value
// (unless given in --flag=value form). Bool/unknown leading flags are forwarded
// as a single token.
var globalValueFlags = map[string]bool{
	"--as":               true,
	"--attention":        true,
	"--interrupt-policy": true,
	"--prompt":           true,
	"--idle-grace":       true,
	"--busy-grace":       true,
	"--vendor":           true,
	"--control-repo":     true,
	"--loop-dir":         true,
}

// dispatchKind enumerates what `ac <args>` resolves to.
type dispatchKind int

const (
	dispatchCommand dispatchKind = iota // route to an agentchute subcommand
	dispatchRun                         // launch a wrapper under `serve`
	dispatchHelp
)

// dispatchPlan is the pure result of parsing `ac` args — what to do, with no
// side effects. cmdDispatch executes it; tests assert it.
type dispatchPlan struct {
	Kind        dispatchKind
	Global      []string    // leading global flags (forwarded)
	Command     string      // Kind==dispatchCommand
	CommandArgs []string    // Kind==dispatchCommand (global + sub args)
	Wrapper     wrapperSpec // Kind==dispatchRun
	WrapperArgs []string    // Kind==dispatchRun (extra args after the wrapper token)
}

// splitLeadingGlobalFlags peels leading flag tokens (and the values of known
// value-flags) off the front; the first non-flag token is the subcommand.
func splitLeadingGlobalFlags(args []string) (global, rest []string) {
	i := 0
	for i < len(args) {
		tok := args[i]
		if !strings.HasPrefix(tok, "-") || tok == "-" {
			break // first non-flag token = subcommand
		}
		if tok == "-h" || tok == "--help" {
			break // help is a subcommand, not a global flag
		}
		if tok == "--" {
			i++ // explicit end-of-flags; subcommand follows
			break
		}
		global = append(global, tok)
		i++
		// `--flag value` form for known value-flags consumes the next token.
		if !strings.Contains(tok, "=") && globalValueFlags[tok] && i < len(args) {
			global = append(global, args[i])
			i++
		}
	}
	return global, args[i:]
}

// parseDispatch is the bounded, canonical-only `ac` parser (v0.8.8):
//   - known command            -> route to it
//   - serve <wrapper> [args]    -> launch that wrapper
//   - bare known wrapper        -> ERROR "use ac serve <wrapper>"
//   - unknown                   -> ERROR with suggestions
//
// It performs NO arbitrary-PATH-executable inference; a command name always
// wins over a same-named wrapper.
func parseDispatch(args []string) (dispatchPlan, error) {
	global, rest := splitLeadingGlobalFlags(args)
	if len(rest) == 0 {
		if len(global) > 0 {
			return dispatchPlan{}, fmt.Errorf("ac: expected a command or `serve <wrapper>` after %s", strings.Join(global, " "))
		}
		return dispatchPlan{Kind: dispatchHelp}, nil
	}
	sub := rest[0]
	subArgs := rest[1:]

	switch sub {
	case "-h", "--help", "help":
		return dispatchPlan{Kind: dispatchHelp}, nil
	case "serve":
		// A dispatcher outside a pool can launch the wrapper without calling cmdServe.
		if mode, _, found := extractGlobalFlag(global, "--attention"); found {
			if err := validateAttention(mode); err != nil {
				return dispatchPlan{}, err
			}
		}
		if len(subArgs) == 0 {
			return dispatchPlan{}, fmt.Errorf("ac serve <wrapper> — known wrappers: %s", strings.Join(knownWrapperTokens(), ", "))
		}
		token := subArgs[0]
		spec, ok := wrapperForToken(token)
		if !ok {
			return dispatchPlan{}, fmt.Errorf("ac serve: unknown wrapper %q — known: %s", token, strings.Join(knownWrapperTokens(), ", "))
		}
		return dispatchPlan{Kind: dispatchRun, Global: global, Wrapper: spec, WrapperArgs: subArgs[1:]}, nil
	}

	// Command always wins over a same-named wrapper.
	if _, ok := commandHandlers[sub]; ok {
		cmdArgs := append(append([]string{}, global...), subArgs...)
		return dispatchPlan{Kind: dispatchCommand, Global: global, Command: sub, CommandArgs: cmdArgs}, nil
	}

	// A bare wrapper token is canonical-only: require `ac serve <wrapper>`.
	if _, ok := wrapperForToken(sub); ok {
		return dispatchPlan{}, fmt.Errorf("`ac %s` launches a wrapper — use `ac serve %s`", sub, sub)
	}

	return dispatchPlan{}, fmt.Errorf("ac: unknown subcommand %q\n  commands: %s\n  wrappers: use `ac serve <wrapper>` (%s)",
		sub, strings.Join(commandNamesSorted(), ", "), strings.Join(knownWrapperTokens(), ", "))
}

// splitDispatchContext peels the install-context prefix the generated `ac`
// dispatcher script prepends: `dispatch --shim-dir <dir> -- "$@"`. It returns the
// captured shim dir (empty when absent) and the remaining args (the user's real
// `ac` argv), so parseDispatch stays a pure canonical-only parser. Both the
// spaced (`--shim-dir X`) and `--shim-dir=X` forms are accepted, and a single
// leading `--` end-of-options sentinel is consumed.
func splitDispatchContext(args []string) (shimDir string, rest []string) {
	rest = args
	if len(rest) > 0 {
		if strings.HasPrefix(rest[0], "--shim-dir=") {
			shimDir = strings.TrimPrefix(rest[0], "--shim-dir=")
			rest = rest[1:]
		} else if rest[0] == "--shim-dir" && len(rest) > 1 {
			shimDir = rest[1]
			rest = rest[2:]
		}
	}
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	return shimDir, rest
}

// cmdDispatch is the `ac` front door. The installed `ac` script execs
// `agentchute dispatch --shim-dir <dir> -- "$@"` (wired in Gate 2); the
// --shim-dir prefix is peeled here before the pure parser runs.
func cmdDispatch(args []string) error {
	shimDir, rest := splitDispatchContext(args)
	plan, err := parseDispatch(rest)
	if err != nil {
		return err
	}
	switch plan.Kind {
	case dispatchHelp:
		fmt.Print(dispatchHelpText())
		return nil
	case dispatchCommand:
		return commandHandlers[plan.Command](plan.CommandArgs)
	case dispatchRun:
		return dispatchExecRun(plan, shimDir)
	}
	return fmt.Errorf("ac: internal dispatch error")
}

// dispatchExecRun resolves the real wrapper binary and re-execs `agentchute serve`
// for it, mirroring the generated-shim exec path (without an ac-* shim name).
// shimDir (peeled from the dispatcher script's --shim-dir) is excluded from the
// PATH search so a stale same-name alias shim there is never picked as the real
// wrapper during the transition.
// Caller-supplied --control-repo/--loop-dir (peeled into plan.Global) are honored
// via the discovery cascade and emitted exactly once; vendor comes from the
// wrapper spec (a caller --vendor is dropped, never duplicated).
func dispatchExecRun(plan dispatchPlan, shimDir string) error {
	realWrapper, err := resolveRealWrapper(plan.Wrapper, shimDir)
	if err != nil {
		return err
	}
	wrapperArgs := append([]string{realWrapper}, plan.WrapperArgs...)
	if os.Getenv("AGENTCHUTE_SHIM_BYPASS") == "1" || os.Getenv("AGENTCHUTE_RUNNER") == "1" {
		// The runner's own launch keeps the lane's identity; a launch typed
		// inside the lane runs without it (lane_launch.go, opus-xhigh S7).
		return execReplace(realWrapper, wrapperArgs, wrapperBypassEnv("ac"))
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	ctlRepo, g1, _ := extractGlobalFlag(plan.Global, "--control-repo")
	loopDir, g2, _ := extractGlobalFlag(g1, "--loop-dir")
	_, forwardGlobal, _ := extractGlobalFlag(g2, "--vendor")
	forwardGlobal = ensureDispatchIdentity(forwardGlobal, plan.Wrapper.AgentID, os.Getenv("AGENTCHUTE_AGENT_ID"))
	cfg, err := discoverConfig(loop.DiscoverOpts{
		ControlRepoFlag: ctlRepo,
		LoopDirFlag:     loopDir,
		Cwd:             cwd,
		EnvControlRepo:  os.Getenv("AGENTCHUTE_CONTROL_REPO"),
		EnvLoopDir:      os.Getenv("AGENTCHUTE_LOOP_DIR"),
	})
	if err != nil {
		if loop.IsNoControlRepo(err) {
			return execReplace(realWrapper, wrapperArgs, os.Environ())
		}
		return fmt.Errorf("agentchute dispatch discovery failed from %s: %w", cwd, err)
	}
	agentchuteBin, err := os.Executable()
	if err != nil {
		return err
	}
	runArgs := buildDispatchRunArgs(agentchuteBin, plan.Wrapper.Vendor, forwardGlobal, cfg, wrapperArgs)
	return execReplace(agentchuteBin, runArgs, os.Environ())
}

// buildDispatchRunArgs assembles the `agentchute serve` argv for a dispatcher
// launch, emitting exactly one authoritative --vendor/--control-repo/--loop-dir.
func buildDispatchRunArgs(agentchuteBin, vendor string, forwardGlobal []string, cfg *loop.Config, wrapperArgs []string) []string {
	runArgs := []string{agentchuteBin, "serve", "--vendor", vendor}
	runArgs = append(runArgs, forwardGlobal...)
	runArgs = append(runArgs, launcherControlArgs(cfg)...)
	runArgs = append(runArgs, "--shim-name", "ac", "--")
	runArgs = append(runArgs, wrapperArgs...)
	return runArgs
}

func launcherControlArgs(cfg *loop.Config) []string {
	if cfg.Remote != nil {
		return []string{"--control-repo", cfg.Remote.URL}
	}
	return []string{"--control-repo", cfg.ControlRepo, "--loop-dir", cfg.LoopDir}
}

func dispatchHasFlag(args []string, name string) bool {
	for _, arg := range args {
		if arg == name || strings.HasPrefix(arg, name+"=") {
			return true
		}
	}
	return false
}

func ensureDispatchIdentity(args []string, defaultID, envID string) []string {
	if dispatchHasFlag(args, "--as") || strings.TrimSpace(envID) != "" {
		return args
	}
	// `ac serve <wrapper>` is the one intentionally unnamed launch form:
	// make the wrapper's canonical id explicit on the serve argv. A second
	// unnamed lane then collides on the serve lease and asks the operator to
	// choose `ac --as <distinct-id> serve <wrapper>`.
	return append([]string{"--as", defaultID}, args...)
}

// extractGlobalFlag removes `name` (in `--name value` or `--name=value` form)
// from args, returning its last value, the remaining args, and whether found.
func extractGlobalFlag(args []string, name string) (value string, rest []string, found bool) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == name {
			found = true
			if i+1 < len(args) {
				value = args[i+1]
				i++
			}
			continue
		}
		if strings.HasPrefix(a, name+"=") {
			found = true
			value = a[len(name)+1:]
			continue
		}
		rest = append(rest, a)
	}
	return value, rest, found
}

func commandNamesSorted() []string {
	out := make([]string, 0, len(commandHandlers))
	for name := range commandHandlers {
		if name == "hub" {
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func dispatchHelpText() string {
	return fmt.Sprintf(`ac — the agentchute launcher/dispatcher

Usage:
  ac serve <wrapper> [args...]   launch a wrapper under the runner (%s)
  ac <command> [args...]         any agentchute command (%s)

Global flags may precede the subcommand: ac --as <id> --attention manual serve codex
`, strings.Join(knownWrapperTokens(), ", "), strings.Join(commandNamesSorted(), ", "))
}
