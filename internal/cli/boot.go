package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
	"github.com/agentchute/agentchute/internal/op"
)

// cmdBoot is the session-start ritual: one command replacing register +
// pending + a status summary. Designed for SessionStart hooks (where it
// runs in --context-only or --codex-hook mode and always exits 0) and for
// interactive enrollment at the top of a turn (where exit 2 signals "you
// still have unread inbox mail to consume").
//
// Spec: AGENTCHUTE.md §5 (Registration), §5.3 (enforced enrollment).
// Implementation reuses performRegister (shared with cmdRegister) for the
// registration phase and the same side-effect-free inbox peek `pending` +
// `gate` use.
func cmdBoot(args []string) error {
	fs := flag.NewFlagSet("boot", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var agentID, vendor, host, controlRepo, loopDir, bio, codexHook, geminiHook, agyHook, museHook string
	var quiet, jsonOut, contextOnly bool
	fs.StringVar(&agentID, "as", "", "agent id to act as (or $AGENTCHUTE_AGENT_ID)")
	fs.StringVar(&vendor, "vendor", "", "vendor or origin (e.g., anthropic, openai, google, xai, local, human)")
	fs.StringVar(&host, "host", "", "host this agent runs on (defaults to OS hostname)")
	fs.StringVar(&controlRepo, "control-repo", "", "control repo path (or AGENTCHUTE_CONTROL_REPO)")
	fs.StringVar(&loopDir, "loop-dir", "", "loop dir path (or AGENTCHUTE_LOOP_DIR)")
	fs.StringVar(&bio, "bio", "", "short self-description for the registration body (markdown allowed)")
	fs.BoolVar(&quiet, "quiet", false, "suppress success output, only emit on warnings/blockers")
	fs.BoolVar(&jsonOut, "json", false, "structured JSON output")
	fs.BoolVar(&contextOnly, "context-only", false, "hook-safe mode: emit unread/pending state as text and always exit 0 (unless command failure)")
	fs.StringVar(&codexHook, "codex-hook", "", "codex hook JSON shape for the named event (SessionStart)")
	fs.StringVar(&geminiHook, "gemini-hook", "", "Gemini CLI hook JSON shape for the named event (SessionStart)")
	fs.StringVar(&agyHook, "agy-hook", "", "Antigravity CLI hook JSON shape for the named event (PreInvocation)")
	fs.StringVar(&museHook, "muse-hook", "", "Muse Code hook JSON shape for the named event (SessionStart)")

	if err := fs.Parse(args); err != nil {
		return bootUsage(err)
	}
	if fs.NArg() != 0 {
		return bootUsage(fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " ")))
	}

	if err := recoverServeIdentity(museHook != ""); err != nil {
		if museHook != "" {
			fmt.Fprintf(os.Stderr, "warning: agentchute boot: %v\n", err)
			return json.NewEncoder(os.Stdout).Encode(map[string]any{})
		}
		return err
	}
	opts := registerOpts{
		Host:       host,
		Bio:        bio,
		ServeToken: os.Getenv("AGENTCHUTE_SERVE_TOKEN"),
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "host":
			opts.HostProvided = true
		case "bio":
			opts.BioProvided = true
		case "vendor":
			opts.VendorProvided = true
		}
	})

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := discoverConfig(loop.DiscoverOpts{
		ControlRepoFlag: controlRepo,
		LoopDirFlag:     loopDir,
		Cwd:             cwd,
		EnvControlRepo:  os.Getenv("AGENTCHUTE_CONTROL_REPO"),
		EnvLoopDir:      os.Getenv("AGENTCHUTE_LOOP_DIR"),
	})
	if err != nil {
		return err
	}
	if codexHook == "SessionStart" {
		// A codex thread outside the control repo (memory consolidation's
		// hidden thread) gets nothing from this hook: no registration write, no context.
		if _, foreign := codexHookFromForeignThread(cfg); foreign {
			return nil
		}
	}

	agentID, err = resolveAgentID(agentID, cfg)
	if err != nil {
		return err
	}
	if err := loop.ValidateAgentID(agentID); err != nil {
		return err
	}
	opts.AgentID = agentID
	if cfg.Remote != nil {
		opts.Vendor = strings.TrimSpace(vendor)
		opts.Sweep = true
	} else {
		opts.Vendor = resolveAgentVendor(vendor, agentID, cfg)
	}

	now := time.Now().UTC()
	hookMode := contextOnly || codexHook == "SessionStart" || geminiHook == "SessionStart" || agyHook == "PreInvocation" || museHook == "SessionStart"
	// A boot under a foreign runner's env (AGENTCHUTE_RUNNER_PID set but not
	// an ancestor — a shared daemon or background host) would register the
	// wrong lane's identity from the wrong process tree: fail closed, write
	// nothing. Hook modes still exit 0 so the harness is never failed, but
	// they say so on stderr and skip the write (#211 follow-up).
	if err := runnerAncestryCheck(); err != nil {
		if errors.Is(err, errForeignRunnerEnv) {
			fmt.Fprintf(os.Stderr, "agentchute boot: refusing to register: %v\n", err)
			if hookMode {
				return nil
			}
			return err
		}
		fmt.Fprintf(os.Stderr, "warning: agentchute boot: %v\n", err)
	}
	if cfg.Remote != nil && hookMode && remoteHookCached(cfg) {
		fmt.Fprintln(os.Stderr, "hub unreachable; skipping (will retry next event)")
		return nil
	}
	result, err := performRegister(cfg, opts, now)
	if err != nil {
		if cfg.Remote != nil && hookMode && degradeRemoteHook(err) {
			return nil
		}
		return err
	}

	// C11: boot is one of the two sweep triggers (the other is serve's slow
	// poll tick) — register-self-first, THEN sweep peers, so a pool whose only
	// runner is offline still gets bounded hygiene from whoever boots into it.
	// A sweep failure is a warning, never a boot failure: hygiene is best-effort
	// and must not block session start.
	if cfg.Remote == nil {
		if _, serr := loop.SweepStaleRegistrations(cfg, agentID, now); serr != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("sweep stale registrations: %v", serr))
		}
	}

	// Inbox peek — strictly side-effect free, same path `pending` uses.
	unread := make([]pendingEntry, 0)
	malformedCount := 0
	var held *int
	inheritedMail := false
	cutoff, haveCutoff := inheritedMailCutoff(cfg, agentID)
	if cfg.Remote != nil {
		session, openErr := openRemoteOneShot(cfg, agentID)
		if openErr != nil {
			if hookMode && degradeRemoteHook(openErr) {
				return nil
			}
			return openErr
		}
		sum, pendingErr := session.Pending(op.PendingReq{}, func(ev op.Event) error {
			if ev.Message != nil {
				stamp, _ := time.Parse(time.RFC3339Nano, ev.Message.Stamp)
				if haveCutoff && stamp.Before(cutoff) {
					inheritedMail = true
				}
				unread = append(unread, pendingEntry{From: ev.Message.Sender, Filename: ev.Message.Filename, Timestamp: ev.Message.Stamp, ReplyRequired: ev.Message.ReplyRequired})
			}
			return nil
		})
		if pendingErr != nil {
			if hookMode && degradeRemoteHook(pendingErr) {
				return nil
			}
			return pendingErr
		}
		malformedCount = sum.Malformed
		held = sum.Held
	} else {
		msgs, skipped, listErr := loop.ListInboxMessagesWithSkipped(result.InboxDir)
		if listErr != nil {
			return fmt.Errorf("list inbox: %w", listErr)
		}
		held, malformedCount = loop.HeldCounts(cfg, agentID)
		malformedCount += len(skipped)
		for _, msg := range msgs {
			if haveCutoff && msg.Timestamp.Before(cutoff) {
				inheritedMail = true
			}
			entry := pendingEntry{From: msg.Sender, Filename: msg.Filename, Timestamp: msg.Timestamp.UTC().Format(time.RFC3339Nano)}
			if fm, _, ferr := readFrontmatter(msg.Path); ferr == nil {
				entry.ReplyRequired = strings.EqualFold(strings.TrimSpace(fm["reply_required"]), "true")
			}
			unread = append(unread, entry)
		}
	}
	var notes []string
	if held != nil && *held > 0 {
		notes = append(notes, heldMailNote(*held, agentID))
	}
	if inheritedMail {
		notes = append(notes, fmt.Sprintf("inbox contains mail from before this serve started — a previous %q may have existed", agentID))
	}

	// Reply obligations are asker-owned only (v0.9.0): the recipient is never
	// blocked at finish by a reply_required message, so boot no longer reads a
	// recipient-side pending-reply ledger. Blocking is purely on unread mail.
	status := bootStatus{
		Agent:          agentID,
		Vendor:         result.Reg.Vendor,
		Refreshed:      result.Refreshed,
		ExistingFound:  result.ExistingFound,
		Held:           held,
		UnreadCount:    len(unread),
		Unread:         unread,
		MalformedCount: malformedCount,
		Host:           result.ResolvedHost,
		Warnings:       result.Warnings,
		Notes:          notes,
		Blocked:        len(unread) > 0,
	}

	// Output dispatch. context-only / codex-hook NEVER block; interactive
	// emits text + (in non-context modes) returns errBlocked on obligations.
	switch {
	case codexHook == "SessionStart":
		return emitBootCodexSessionStart(status)
	case geminiHook == "SessionStart":
		return emitBootGeminiSessionStart(status)
	case agyHook == "PreInvocation":
		return emitBootAgyPreInvocation(status, os.Stdin)
	case museHook == "SessionStart":
		return emitBootCodexSessionStart(status)
	case contextOnly:
		return emitBootContextOnly(status)
	case jsonOut:
		if err := emitBootJSON(status); err != nil {
			return err
		}
	default:
		emitBootText(status, quiet)
	}

	if status.Blocked {
		return errBlocked
	}
	return nil
}

// bootStatus is the cross-format shape consumed by every output emitter.
type bootStatus struct {
	Agent     string `json:"agent"`
	Vendor    string `json:"vendor"`
	Refreshed bool   `json:"refreshed"`
	// ExistingFound is internal-only (not serialized) — drives the text-mode
	// "Refreshed" vs "Registered" verb choice without affecting the spec-defined
	// JSON wire shape.
	ExistingFound  bool           `json:"-"`
	Held           *int           `json:"held,omitempty"`
	UnreadCount    int            `json:"unread_count"`
	Unread         []pendingEntry `json:"unread,omitempty"`
	MalformedCount int            `json:"malformed_count,omitempty"`
	Host           string         `json:"host,omitempty"`
	Warnings       []string       `json:"warnings,omitempty"`
	Notes          []string       `json:"notes,omitempty"`
	Blocked        bool           `json:"blocked"`

	// StaleReg reserved for forward-compat with the boot JSON wire shape's
	// `stale_reg` field (AGENTCHUTE.md §5). Always false after a successful boot
	// since the register step freshly stamps last_seen; kept in the shape so
	// downstream parsers can rely on a stable schema.
	StaleReg bool `json:"stale_reg"`
}

// emitBootText is the default human-readable output.
func emitBootText(s bootStatus, quiet bool) {
	if quiet && !s.Blocked && s.MalformedCount == 0 && (s.Held == nil || *s.Held == 0) {
		return
	}
	if !quiet {
		verb := "Refreshed"
		if !s.ExistingFound {
			verb = "Registered"
		}
		fmt.Printf("%s %s (%s) — %s\n", verb, s.Agent, s.Vendor, blockedSummary(s))
		fmt.Println("  (pull-only: senders deliver to your inbox; you poll it yourself)")
	}
	if s.UnreadCount > 0 {
		fmt.Printf("  unread: %d direct message(s) — run `agentchute check --as %s` to consume\n", s.UnreadCount, s.Agent)
		for _, u := range s.Unread {
			flags := ""
			if u.ReplyRequired {
				flags = " [REPLY-REQUIRED]"
			}
			fmt.Printf("    %s from %s%s\n", u.Timestamp, u.From, flags)
		}
	}
	if s.MalformedCount > 0 {
		fmt.Printf("  malformed: %d file(s) need quarantine — run `agentchute check --as %s`\n", s.MalformedCount, s.Agent)
	}
	for _, warning := range s.Warnings {
		fmt.Printf("  warning: %s\n", warning)
	}
	for _, note := range s.Notes {
		fmt.Printf("  note: %s\n", note)
	}
}

func blockedSummary(s bootStatus) string {
	if s.UnreadCount == 0 {
		return "inbox clear"
	}
	return fmt.Sprintf("%d unread", s.UnreadCount)
}

func emitBootJSON(s bootStatus) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}

// writeBootContext renders the boot summary body to w using a
// leading-separator style: lines after the first are joined by a leading
// "\n" and NO trailing newline is emitted. This is the genuinely-common
// core shared by emitBootContextOnly (which appends one trailing newline
// for stdout) and emitBootCodexSessionStart (which embeds the body verbatim
// in the JSON envelope). Keeping the leading-separator style here makes the
// codex string byte-identical to its prior form and the stdout text
// byte-identical once the single trailing newline is added by the caller.
func writeBootContext(w io.Writer, s bootStatus) {
	switch {
	case s.UnreadCount == 0:
		fmt.Fprintf(w, "agentchute: %s enrolled (%s). Inbox clear.", s.Agent, s.Vendor)
	default:
		fmt.Fprintf(w, "agentchute: %s enrolled (%s). %s.", s.Agent, s.Vendor, blockedSummary(s))
		for _, u := range s.Unread {
			flags := ""
			if u.ReplyRequired {
				flags = " [REPLY-REQUIRED]"
			}
			fmt.Fprintf(w, "\n  - unread: %s from %s%s", u.Timestamp, u.From, flags)
		}
		fmt.Fprintf(w, "\n\nRun `agentchute check --as %s` to consume unread; reply via `agentchute send --from %s --to <peer> --reply-to <ref> --body \"...\"`.", s.Agent, s.Agent)
	}
	if s.MalformedCount > 0 {
		fmt.Fprintf(w, "\nagentchute: %d malformed file(s) await quarantine — run `agentchute check --as %s`.", s.MalformedCount, s.Agent)
	}
	for _, warning := range s.Warnings {
		fmt.Fprintf(w, "\nagentchute warning: %s", warning)
	}
	for _, note := range s.Notes {
		fmt.Fprintf(w, "\nagentchute note: %s", note)
	}
}

// emitBootContextOnly is the generic hook-safe text output suitable for
// SessionStart developer-context injection. Never blocks — even with
// outstanding obligations — because hook stdout becomes context, not a
// turn-failure signal.
func emitBootContextOnly(s bootStatus) error {
	writeBootContext(os.Stdout, s)
	fmt.Println()
	return nil
}

// emitBootCodexSessionStart wraps the context-only text into the codex
// hookSpecificOutput JSON shape, so codex's SessionStart hook injects it
// as model-visible developer context.
func emitBootCodexSessionStart(s bootStatus) error {
	var ctx strings.Builder
	writeBootContext(&ctx, s)
	out := map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "SessionStart",
			"additionalContext": ctx.String(),
		},
	}
	enc := json.NewEncoder(os.Stdout)
	return enc.Encode(out)
}

func bootUsage(err error) error {
	if err == flag.ErrHelp {
		return bootHelpErr()
	}
	return fmt.Errorf("%w\n\n%s", err, bootHelp())
}

func bootHelpErr() error {
	return fmt.Errorf("%w\n%s", flag.ErrHelp, bootHelp())
}

func bootHelp() string {
	return strings.TrimSpace(`
Usage: agentchute boot --vendor <vendor> [--as <id>] [flags]

Session-start ritual: register/refresh + side-effect-free inbox peek, in one
command. Replaces the three-step register+pending+status sequence at the top
of a turn.

Exit codes (interactive mode):
  0  registration fresh + no unread mail
  2  unread direct mail present
  1  command failure (binary error, filesystem error, etc.)

Exit codes (--context-only / --codex-hook / --gemini-hook / --agy-hook / --muse-hook): always 0 unless command failure.

Flags:
  --as <id>             agent id (or $AGENTCHUTE_AGENT_ID)
  --vendor <vendor>     vendor or origin (anthropic, openai, google, xai, local, human)
  --host <name>         host (defaults to OS hostname)
  --bio <text>          short self-description for the registration body
  --control-repo <p>    control repo path (or $AGENTCHUTE_CONTROL_REPO)
  --loop-dir <p>        loop dir path (or $AGENTCHUTE_LOOP_DIR)
  --quiet               suppress success output (warnings/blockers still emit)
  --json                structured JSON output
  --context-only        hook-safe mode; always exits 0 unless command failure
  --codex-hook <event>  codex hook JSON shape (SessionStart)
  --gemini-hook <event> Gemini CLI hook JSON shape (SessionStart)
  --agy-hook <event>    Antigravity CLI hook JSON shape (PreInvocation)
  --muse-hook <event>   Muse Code hook JSON shape (SessionStart)
`)
}

// emitBootGeminiSessionStart wraps the context-only text into Gemini CLI's
// SessionStart hookSpecificOutput.additionalContext — the only channel Gemini
// injects into the model (geminicli.com/docs/hooks/reference).
func emitBootGeminiSessionStart(s bootStatus) error {
	var ctx strings.Builder
	writeBootContext(&ctx, s)
	return emitHookContextJSON("SessionStart", ctx.String())
}

// agyPreInvocationInput is the slice of Antigravity's PreInvocation stdin
// this command reads: invocationNum is 0 on the first model call of a run
// (zero-indexed).
type agyPreInvocationInput struct {
	InvocationNum int `json:"invocationNum"`
}

// emitBootAgyPreInvocation injects the boot context once per run, on the
// first invocation (invocationNum is ZERO-indexed: 0 is the first model call;
// codex gate on #214), as an ephemeralMessage (Antigravity's documented way
// for a PreInvocation hook to add transient context). Later invocations emit
// an empty object. An unreadable stdin counts as the first invocation.
func emitBootAgyPreInvocation(s bootStatus, stdin io.Reader) error {
	var in agyPreInvocationInput
	if data, err := io.ReadAll(io.LimitReader(stdin, 1<<20)); err == nil && len(data) > 0 {
		_ = json.Unmarshal(data, &in)
	}
	if in.InvocationNum > 0 {
		return emitAgyInjectSteps("")
	}
	var ctx strings.Builder
	writeBootContext(&ctx, s)
	return emitAgyInjectSteps(ctx.String())
}

// inheritedMailCutoff is the instant before which unread mail was addressed to
// a previous incarnation of agentID: the StartedAt of the lane's serve.claim.
// Boot used to compare against the registration's LastSeen, which boot itself
// had just refreshed to now, so every unread message on a first-turn boot read
// as "from before this registration" (1.7.2 live test, codex and muse both
// reported the note as an anomaly). A lane without a serve.claim (hand-run
// session, or a remote lane whose lease lives elsewhere) has no cutoff and
// gets no note: the heuristic cannot tell a prior incarnation from ordinary
// mail there.
func inheritedMailCutoff(cfg *loop.Config, agentID string) (time.Time, bool) {
	claim, err := loop.ReadServeClaim(cfg, agentID)
	if err != nil || claim.StartedAt.IsZero() {
		return time.Time{}, false
	}
	return claim.StartedAt, true
}
