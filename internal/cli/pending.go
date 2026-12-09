package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
	"github.com/agentchute/agentchute/internal/op"
)

// cmdPending lists unread inbox messages without archiving, quarantining,
// or poking peers. Strictly side-effect-free; safe to invoke from hooks.
// Distinct from `check` which is the consume-and-archive operation.
//
// Lifecycle hooks should prefer `pending` (or `boot --context-only`) over
// bare `check`; see AGENTCHUTE.md §6.3 and the v0.1.1 spec.
func cmdPending(args []string) error {
	fs := flag.NewFlagSet("pending", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var agentID, vendor, controlRepo, loopDir, staleAfter, codexHook, claudeHook, geminiHook, agyHook, museHook string
	var jsonOut, failIfAny, showBody bool
	fs.StringVar(&agentID, "as", "", "agent id to act as (or $AGENTCHUTE_AGENT_ID)")
	fs.StringVar(&vendor, "vendor", "", "vendor or origin (anthropic, openai, google, xai)")
	fs.StringVar(&controlRepo, "control-repo", "", "control repo path (or $AGENTCHUTE_CONTROL_REPO)")

	fs.StringVar(&loopDir, "loop-dir", "", "loop dir path (or AGENTCHUTE_LOOP_DIR)")
	fs.BoolVar(&jsonOut, "json", false, "structured JSON output")
	fs.BoolVar(&failIfAny, "fail-if-any", false, "exit 2 if any unread messages")
	fs.BoolVar(&showBody, "show-body", false, "include message body in output (default: frontmatter only)")
	fs.StringVar(&staleAfter, "stale-after", "", "annotate (not filter) messages older than this duration (default 24h; 0s disables)")
	fs.StringVar(&codexHook, "codex-hook", "", "emit codex-specific hook JSON shape for the named event (UserPromptSubmit)")
	fs.StringVar(&claudeHook, "claude-hook", "", "emit Claude-Code-specific hook JSON shape for the named event (UserPromptSubmit)")
	fs.StringVar(&geminiHook, "gemini-hook", "", "emit Gemini CLI hook JSON shape for the named event (BeforeAgent)")
	fs.StringVar(&agyHook, "agy-hook", "", "emit Antigravity CLI hook JSON shape for the named event (PreInvocation)")
	fs.StringVar(&museHook, "muse-hook", "", "emit Muse Code hook JSON shape for the named event (UserPromptSubmit)")

	if err := fs.Parse(args); err != nil {
		return pendingUsage(err)
	}
	if fs.NArg() != 0 {
		return pendingUsage(fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " ")))
	}
	if err := recoverServeIdentity(museHook != ""); err != nil {
		fmt.Fprintf(os.Stderr, "warning: agentchute pending: %v\n", err)
		if museHook != "" {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{})
		}
		return nil
	}
	_ = warnRunnerAncestry("pending")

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
	if codexHook == "UserPromptSubmit" {
		// A codex thread outside the control repo (memory consolidation's
		// hidden thread) gets nothing from this hook: no unread-mail context.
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

	// Staleness annotation is ON BY DEFAULT at the same threshold `check`
	// banners at (oldMailBannerAfter). It used to default to zero — annotate
	// nothing unless --stale-after was passed — and no installed hook template
	// passes it, so the wake cue that reaches a model carried a raw RFC3339
	// timestamp and nothing else. That is the gap behind the 2026-08-14
	// incident: a lane woke to ~31h-old mail, read it as current, and
	// broadcast a false alarm. `--stale-after 0s` still disables annotation.
	staleThreshold := oldMailBannerAfter
	if staleAfter != "" {
		d, err := time.ParseDuration(staleAfter)
		if err != nil {
			return fmt.Errorf("invalid --stale-after: %w", err)
		}
		staleThreshold = d
	}

	now := time.Now().UTC()
	needsBoot := false
	malformed := 0
	var held *int
	entries := make([]pendingEntry, 0)
	var owedEntries []loop.OwedEntry
	if cfg.Remote != nil {
		if remoteHookCached(cfg) {
			fmt.Fprintln(os.Stderr, "hub unreachable; skipping (will retry next event)")
			return nil
		}
		session, openErr := openRemoteOneShot(cfg, agentID)
		if openErr != nil {
			if degradeRemoteHook(openErr) {
				return nil
			}
			return openErr
		}
		emit := func(ev op.Event) error {
			switch {
			case ev.Message != nil:
				stamp, _ := time.Parse(time.RFC3339Nano, ev.Message.Stamp)
				entry := pendingEntry{From: ev.Message.Sender, Filename: ev.Message.Filename, Timestamp: ev.Message.Stamp, Age: humanAge(now.Sub(stamp)), ReplyRequired: ev.Message.ReplyRequired}
				if showBody && ev.Message.Body != nil {
					entry.Body = loop.ExtractMessageBody(ev.Message.Body)
				}
				if staleThreshold > 0 && now.Sub(stamp) > staleThreshold {
					entry.Stale = true
				}
				entries = append(entries, entry)
			case ev.Note != nil && ev.Note.Level == op.NoteWarn:
				fmt.Fprintln(os.Stderr, "WARNING:", ev.Note.Msg)
			case ev.Owed != nil:
				owedEntries = append(owedEntries, loop.OwedEntry{To: ev.Owed.To, From: ev.Owed.From, Stamp: ev.Owed.Stamp, Suffix: ev.Owed.Suffix, By: ev.Owed.By, RecordedAt: ev.Owed.RecordedAt})
			}
			return nil
		}
		sum, pendingErr := session.Pending(op.PendingReq{ShowBody: showBody}, emit)
		if pendingErr != nil {
			if degradeRemoteHook(pendingErr) {
				return nil
			}
			return pendingErr
		}
		needsBoot = sum.NeedsBoot
		malformed = sum.Malformed
		held = sum.Held
	} else {
		// v0.2.1 enforced enrollment: pending remains a read-only report.
		if _, err := os.Stat(cfg.AgentRegistrationPath(agentID)); err != nil {
			if os.IsNotExist(err) {
				needsBoot = true
			} else {
				return fmt.Errorf("stat own registration: %w", err)
			}
		}
		msgs, skipped, listErr := loop.ListInboxMessagesWithSkipped(cfg.AgentInboxDir(agentID))
		if listErr != nil {
			if errors.Is(listErr, loop.ErrInboxMissing) {
				needsBoot = true
				msgs, skipped = nil, nil
			} else {
				return fmt.Errorf("list inbox: %w", listErr)
			}
		}
		held, malformed = loop.HeldCounts(cfg, agentID)
		malformed += len(skipped)
		if owed, oerr := loop.LoadOwedLedger(cfg, agentID); oerr == nil {
			if n := len(owed.Retired); n > 0 {
				fmt.Fprintln(os.Stderr, "WARNING:", loop.RetiredOwedWarning(n))
			}
			owedEntries = owed.OutstandingOwed()
		}
		entries = make([]pendingEntry, 0, len(msgs))
		for _, msg := range msgs {
			entry := pendingEntry{From: msg.Sender, Filename: msg.Filename, Timestamp: msg.Timestamp.UTC().Format(time.RFC3339Nano), Age: humanAge(now.Sub(msg.Timestamp.UTC()))}
			fm, body, ferr := readFrontmatter(msg.Path)
			if ferr == nil {
				entry.ReplyRequired = strings.EqualFold(strings.TrimSpace(fm["reply_required"]), "true")
				if showBody {
					entry.Body = body
				}
			}
			if staleThreshold > 0 && now.Sub(msg.Timestamp.UTC()) > staleThreshold {
				entry.Stale = true
			}
			entries = append(entries, entry)
		}
	}

	// Emit output. The two --*-hook modes emit wrapper-specific JSON shapes
	// designed to inject `additionalContext` into the model's developer
	// context for that hook event. They never exit nonzero — the hook is
	// for information, not lifecycle gating.
	if claudeHook == "UserPromptSubmit" || museHook == "UserPromptSubmit" {
		return emitClaudeUserPromptSubmit(entries, owedEntries, malformed, held, needsBoot, agentID)
	}
	if codexHook == "UserPromptSubmit" {
		return emitCodexUserPromptSubmit(entries, owedEntries, malformed, held, needsBoot, agentID)
	}
	if geminiHook == "BeforeAgent" {
		return emitHookContextJSON("BeforeAgent", buildPendingContext(entries, owedEntries, malformed, held, needsBoot, agentID))
	}
	if agyHook == "PreInvocation" {
		if len(entries) == 0 && len(owedEntries) == 0 && malformed == 0 && (held == nil || *held == 0) && !needsBoot {
			return emitAgyInjectSteps("")
		}
		return emitAgyInjectSteps(buildPendingContext(entries, owedEntries, malformed, held, needsBoot, agentID))
	}
	if jsonOut {
		return emitPendingJSON(entries, owedEntries, malformed, held, needsBoot, agentID)
	}
	emitPendingText(entries, owedEntries, malformed, held, needsBoot, agentID)

	// Exit code: 0 by default. With --fail-if-any, exit 2 if the inbox has
	// unread mail OR the agent needs boot — the reasons a scheduler should wake
	// the wrapper. Owed obligations are asker-owned and NON-BLOCKING (v0.9.0):
	// they never force a wake (mirrors gate not blocking + poller not waking on
	// owed), so they are surfaced but excluded from the --fail-if-any predicate.
	if failIfAny && (needsBoot || len(entries) > 0) {
		return errFailIfAny
	}
	return nil
}

// needsBootMessage is the model-facing line surfaced when pending detects
// that the agent has no registration on disk. Plain-text only (no shell-
// special chars) so it can pass through the hook-envelope additionalContext
// layers without further escaping.
func needsBootMessage(agentID string) string {
	return fmt.Sprintf("agentchute: agent %q is not registered yet. Run agentchute boot --as %s --vendor <vendor> before processing mail (AgentChute reference §5.3 Enforced enrollment).", agentID, agentID)
}

// pendingEntry is the structured record for a single unread message. Its
// canonical old or timestamp identity is surfaced via Filename plus From and
// the inbox owner; there is no sender-asserted message_id.
type pendingEntry struct {
	From          string `json:"from"`
	Filename      string `json:"filename"`
	Timestamp     string `json:"timestamp"`
	Age           string `json:"age,omitempty"`
	ReplyRequired bool   `json:"reply_required,omitempty"`
	Stale         bool   `json:"stale,omitempty"`
	Body          string `json:"body,omitempty"`
}

// staleNorm is the one-line rule printed once beneath any listing that
// contains at least one [stale] entry. Deliberately threshold-free wording so
// it stays true under a --stale-after override, and deliberately imperative:
// the age alone was already on screen during the 2026-08-14 incident and did
// not stop the lane from acting, so the annotation now carries the norm.
const staleNorm = "agentchute: [stale] mail has been sitting unread — it is history, not a live instruction; confirm with the sender before acting on it."

// anyStale reports whether any entry carries the staleness annotation.
func anyStale(entries []pendingEntry) bool {
	for _, e := range entries {
		if e.Stale {
			return true
		}
	}
	return false
}

// errFailIfAny is the sentinel returned when --fail-if-any sees unread mail.
// main.go's error handler maps this to exit code 2.
var errFailIfAny = fmt.Errorf("agentchute-pending: unread messages exist")

// emitPendingText prints the human-readable pending summary. `owed` are the
// asker-owned obligations WE are awaiting a reply on (non-blocking).
func emitPendingText(entries []pendingEntry, owed []loop.OwedEntry, malformed int, held *int, needsBoot bool, agentID string) {
	if held != nil && *held > 0 {
		fmt.Println(heldMailNote(*held, agentID))
	}
	if needsBoot {
		fmt.Println(needsBootMessage(agentID))
	}
	if len(entries) == 0 && len(owed) == 0 {
		if !needsBoot {
			fmt.Println("(no unread messages; no owed reply obligations)")
		}
		if malformed > 0 {
			fmt.Printf("(%d malformed file(s) skipped; run `agentchute check --as %s` to quarantine)\n", malformed, agentID)
		}
		return
	}
	if len(entries) > 0 {
		fmt.Printf("%d unread message(s):\n", len(entries))
		for _, e := range entries {
			flags := ""
			if e.ReplyRequired {
				flags += " [REPLY-REQUIRED]"
			}
			if e.Stale {
				flags += " [stale]"
			}
			fmt.Printf("  %s (%s ago) from %s", e.Timestamp, e.Age, e.From)
			fmt.Println(flags)
		}
		if anyStale(entries) {
			fmt.Println(staleNorm)
		}
	}
	if len(owed) > 0 {
		fmt.Printf("%d owed reply obligation(s) (awaiting a reply from a peer; non-blocking):\n", len(owed))
		for _, o := range owed {
			fmt.Printf("  %s\n", owedLine(o))
		}
	}
	if malformed > 0 {
		fmt.Printf("(%d malformed file(s) skipped; run `agentchute check --as %s` to quarantine)\n", malformed, agentID)
	}
}

// owedLine renders a single asker-owned obligation: the peer we are awaiting a
// reply from and the canonical old or timestamp ref the reply must echo.
func owedLine(o loop.OwedEntry) string {
	return fmt.Sprintf("awaiting reply from %s — %s", o.To, o.Key().RefString())
}

// emitPendingJSON prints the structured JSON form. `owed` are the asker-owned
// obligations WE are awaiting a reply on (non-blocking).
func emitPendingJSON(entries []pendingEntry, owed []loop.OwedEntry, malformed int, held *int, needsBoot bool, agentID string) error {
	out := struct {
		Held            *int             `json:"held,omitempty"`
		Count           int              `json:"count"`
		Malformed       int              `json:"malformed_skipped"`
		OwedOutstanding int              `json:"owed_outstanding"`
		NeedsBoot       bool             `json:"needs_boot,omitempty"`
		BootHint        string           `json:"boot_hint,omitempty"`
		Messages        []pendingEntry   `json:"messages"`
		Owed            []loop.OwedEntry `json:"owed,omitempty"`
	}{
		Held:            held,
		Count:           len(entries),
		Malformed:       malformed,
		OwedOutstanding: len(owed),
		NeedsBoot:       needsBoot,
		Messages:        entries,
		Owed:            owed,
	}
	if needsBoot {
		out.BootHint = needsBootMessage(agentID)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// buildPendingContext renders the shared developer-context text used by both
// the --codex-hook and --claude-hook UserPromptSubmit emitters. The text is
// the same regardless of wrapper — only the surrounding JSON envelope
// differs (and even that converged: Claude Code and codex-cli both accept
// the same `hookSpecificOutput.additionalContext` nested shape).
func buildPendingContext(entries []pendingEntry, owed []loop.OwedEntry, malformed int, held *int, needsBoot bool, agentID string) string {
	var ctx strings.Builder
	if held != nil && *held > 0 {
		fmt.Fprintln(&ctx, heldMailNote(*held, agentID))
	}
	if needsBoot {
		ctx.WriteString(needsBootMessage(agentID))
		ctx.WriteString("\n")
	}
	switch {
	case len(entries) == 0 && len(owed) == 0:
		if !needsBoot {
			ctx.WriteString("agentchute: no unread messages; no owed reply obligations.")
		}
	default:
		if len(entries) > 0 {
			fmt.Fprintf(&ctx, "agentchute: %d unread message(s) in your inbox:\n", len(entries))
			for _, e := range entries {
				// Age and [stale] are the point of this line: the wake cue is
				// the FIRST thing a returning lane reads, and until now it
				// printed only an absolute timestamp, leaving the model to do
				// date arithmetic it demonstrably does not do (2026-08-14).
				// emitPendingText already carried [stale]; this model-facing
				// path silently dropped it.
				fmt.Fprintf(&ctx, "  - %s (%s ago) from %s", e.Timestamp, e.Age, e.From)
				if e.ReplyRequired {
					ctx.WriteString(" [REPLY-REQUIRED]")
				}
				if e.Stale {
					ctx.WriteString(" [stale]")
				}
				ctx.WriteString("\n")
			}
			if anyStale(entries) {
				ctx.WriteString(staleNorm)
				ctx.WriteString("\n")
			}
		}
		if len(owed) > 0 {
			fmt.Fprintf(&ctx, "agentchute: %d owed reply obligation(s) awaiting a reply from a peer (non-blocking):\n", len(owed))
			for _, o := range owed {
				fmt.Fprintf(&ctx, "  - %s\n", owedLine(o))
			}
		}
		fmt.Fprintf(&ctx, "Run `agentchute check --as %s` to claim and read, and reply via `agentchute send --from %s --to <peer> --reply-to <ref> --body \"...\"`.", agentID, agentID)
	}
	if malformed > 0 {
		fmt.Fprintf(&ctx, "\n(%d malformed file(s) need quarantine; run `agentchute check --as %s`.)", malformed, agentID)
	}
	return ctx.String()
}

// emitCodexUserPromptSubmit emits the codex-specific hookSpecificOutput
// JSON shape that injects the pending summary into model-visible developer
// context. Always exits 0 (returned error nil) so the hook never fails the
// turn just because mail is pending.
func emitCodexUserPromptSubmit(entries []pendingEntry, owed []loop.OwedEntry, malformed int, held *int, needsBoot bool, agentID string) error {
	return emitHookContextJSON("UserPromptSubmit", buildPendingContext(entries, owed, malformed, held, needsBoot, agentID))
}

// emitClaudeUserPromptSubmit emits the Claude-Code-specific hook JSON shape
// for UserPromptSubmit. Verified against code.claude.com/docs/en/hooks.md:
// Claude expects `hookSpecificOutput.additionalContext` nested (NOT
// top-level `additionalContext`), exit 0 required. Convergent with codex's
// schema; the structural difference between this and emitCodexUserPromptSubmit
// is currently zero. Kept as a distinct emitter so future wrapper-specific
// fields (Claude's `sessionTitle`, codex's `statusMessage`, etc.) can
// diverge without forcing a callsite change.
func emitClaudeUserPromptSubmit(entries []pendingEntry, owed []loop.OwedEntry, malformed int, held *int, needsBoot bool, agentID string) error {
	return emitHookContextJSON("UserPromptSubmit", buildPendingContext(entries, owed, malformed, held, needsBoot, agentID))
}

// emitHookContextJSON writes the canonical hookSpecificOutput envelope to
// stdout. Used by both wrapper-specific UserPromptSubmit emitters.
func emitHookContextJSON(event, additionalContext string) error {
	out := map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     event,
			"additionalContext": additionalContext,
		},
	}
	enc := json.NewEncoder(os.Stdout)
	return enc.Encode(out)
}

// readFrontmatter parses the leading frontmatter block from a message
// file via loop.ParseMessageFrontmatter + loop.ExtractMessageBody. Both
// helpers use the trimmed-delimiter semantics shared with
// loop.ValidateMessageFrontmatter, so `pending` / `boot` hook context
// surfaces the same fields the consume path records — a hand-protocol
// message with `---   \n` no longer shows a blank reply_required just
// because of trailing whitespace on the delimiter (codex final-pass note on
// 0d468fa).
func readFrontmatter(path string) (map[string]string, string, error) {
	// Cap the read at the inbox message limit, matching the consume path
	// (check.go). pending/boot are hook-safe peek paths; a
	// peer could plant a validly named but oversized inbox file, and reading
	// it unbounded just to inspect frontmatter would let that peer OOM the
	// consumer.
	data, err := loop.ReadFileLimit(path, loop.MaxInboxMessageBytes)
	if err != nil {
		return nil, "", err
	}
	return loop.ParseMessageFrontmatter(data), loop.ExtractMessageBody(data), nil
}

// pendingUsage prints the pending command help and returns ErrHelp.
func pendingUsage(err error) error {
	if err == flag.ErrHelp {
		return pendingHelpErr()
	}
	return fmt.Errorf("%w\n\n%s", err, pendingHelp())
}

func pendingHelpErr() error {
	return fmt.Errorf("%w\n%s", flag.ErrHelp, pendingHelp())
}

func pendingHelp() string {
	return strings.TrimSpace(`
Usage: agentchute pending [--vendor <vendor>] [--as <id>] [flags]

List unread inbox messages without archiving, quarantining, or poking peers.
Strictly side-effect-free; safe to invoke from lifecycle hooks. Distinct from
'agentchute check' which is the consume-and-archive operation.

Flags:
  --as <id>             agent id (or $AGENTCHUTE_AGENT_ID)
  --vendor <vendor>     vendor or origin (anthropic, openai, google, xai)
  --control-repo <p>    control repo path (or $AGENTCHUTE_CONTROL_REPO)

  --loop-dir <path>     loop dir path (or $AGENTCHUTE_LOOP_DIR)
  --json                structured JSON output
  --fail-if-any         exit 2 if any unread messages
  --show-body           include message body in output
  --stale-after <dur>   annotate (not filter) messages older than this
                        (default 24h, matching check's stale banner; 0s off)
  --codex-hook <event>  emit codex-specific hook JSON (UserPromptSubmit)
  --gemini-hook <event> emit Gemini CLI hook JSON (BeforeAgent)
  --agy-hook <event>    emit Antigravity CLI hook JSON (PreInvocation)
  --muse-hook <event>   emit Muse Code hook JSON (UserPromptSubmit)
  --claude-hook <event> emit Claude-Code-specific hook JSON (UserPromptSubmit)
`)
}

// pendingPath is exported for tests to assert on path construction.
func pendingPath(cfg *loop.Config, agentID string) string {
	return filepath.Clean(cfg.AgentInboxDir(agentID))
}

// emitAgyInjectSteps writes Antigravity's PreInvocation/PostInvocation
// response: `{"injectSteps":[{"ephemeralMessage": …}]}` to add transient
// context, or `{}` when there is nothing to add
// (https://antigravity.google/docs/hooks/ — there is no additionalContext
// field in that contract).
func emitAgyInjectSteps(message string) error {
	out := map[string]any{}
	if message != "" {
		out["injectSteps"] = []map[string]any{{"ephemeralMessage": message}}
	}
	enc := json.NewEncoder(os.Stdout)
	return enc.Encode(out)
}

func heldMailNote(count int, agentID string) string {
	return fmt.Sprintf("%d held message(s). Run `agentchute check --as %s` to read them again.", count, agentID)
}
