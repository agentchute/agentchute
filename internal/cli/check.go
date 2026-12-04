package cli

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/agentchute/agentchute/internal/hubclient"
	"github.com/agentchute/agentchute/internal/loop"
	"github.com/agentchute/agentchute/internal/op"
)

// oldMailBannerAfter is the age threshold (v2.5 plan A3, C18) past which
// `check` announces a message's age above its body. Decision §4: the tool
// surfaces age loudly, the reader judges relevance — no expiry, no auto-action.
//
// It is also `pending`'s DEFAULT staleness threshold, so the wake cue and the
// consume banner agree on what "stale" means; `pending --stale-after` overrides
// it (and `--stale-after 0s` disables the annotation entirely).
const oldMailBannerAfter = 24 * time.Hour

// messageAge returns how long ago msg was sent, relative to now. The lister
// populates msg.Timestamp from the embedded timestamp for new-format messages
// and from file mtime for legacy seq messages.
func messageAge(msg loop.Message, now time.Time) time.Duration {
	return now.Sub(msg.Timestamp)
}

// humanAge renders d as a compact age for operator- and model-facing output:
// "45m", "31h", "3d". It exists because the original C18 banner rendered every
// age in whole days via int(age.Hours()/24), so a 31h-old message — exactly
// the age of the mail that triggered the 2026-08-14 stale-mail incident — read
// as "1 days old": both ungrammatical and misleadingly coarse. Sub-minute and
// negative ages (peers on different clocks writing the same shared loop dir)
// render as "0m" rather than a nonsense negative.
func humanAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "0m"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func cmdCheck(args []string) error {
	return checkTo(args, os.Stdout)
}

// A failed output write must stop the local claim loop and the remote reader.
func checkTo(args []string, out io.Writer) error {
	out = checkOutput{out}
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var agentID, vendor, controlRepo, loopDir string
	var noArchive bool
	var limit int
	fs.StringVar(&agentID, "as", "", "agent id to act as (or $AGENTCHUTE_AGENT_ID)")
	fs.StringVar(&vendor, "vendor", "", "vendor or origin (anthropic, openai, google, xai)")
	fs.StringVar(&controlRepo, "control-repo", "", "control repo path (or AGENTCHUTE_CONTROL_REPO)")
	fs.StringVar(&loopDir, "loop-dir", "", "loop dir path (or AGENTCHUTE_LOOP_DIR)")
	fs.BoolVar(&noArchive, "no-archive", false, "dry run: suppress inbox side effects (no archive or quarantine); own last_seen still updates")
	fs.IntVar(&limit, "limit", 0, "process at most N messages this turn (0 = no limit)")
	var budgetBytes int
	fs.IntVar(&budgetBytes, "budget-bytes", op.DefaultClaimBudgetBytes, "stop claiming once this many rendered bytes have been displayed; at least one message is always claimed (0 = no budget)")

	if err := fs.Parse(args); err != nil {
		return checkUsage(err)
	}
	if fs.NArg() != 0 {
		return checkUsage(fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " ")))
	}
	if err := requireRunnerAncestry("check"); err != nil {
		return err
	}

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

	agentID, err = resolveAgentID(agentID, cfg)
	if err != nil {
		return err
	}
	if err := loop.ValidateAgentID(agentID); err != nil {
		return err
	}

	// No self-denial while this session's own latch is armed (mail-flow
	// decision 2026-09-17, item B). check used to refuse a second run in the
	// same guarded session, and the PreToolUse guard denied it too; with every
	// gate phase blocking on unread mail, mail landing mid-turn forced the lane
	// to END ITS TURN to read it. A re-check is safe at both layers: it never
	// archives and never clears the latch — it arms it (below) — and op.Claim
	// replays every uncommitted message as REDELIVERED on every call, so
	// nothing a lane holds can go unseen. `ack` keeps its self-denial: it is
	// the commit, and turn-end is the only path that may commit and clear the
	// latch together.

	now := time.Now().UTC()

	// v2.5 plan A7/C23: set the guard latch at the FIRST message event of any
	// kind — redelivered residue included, and in both the normal and
	// --no-archive paths — BEFORE rendering it (E1). The latch is LOCAL state
	// (§6.6), so it is the EMITTER's job, never the op's: a disconnect after one
	// displayed message must still leave the latch armed over the claimed
	// residue. latchArmed makes repeat calls within this one invocation cheap
	// no-ops (maybeSetGuardLatch is already idempotent per-session, but a large
	// inbox would otherwise re-take the state lock once per displayed message).
	latchArmed := false
	setLatch := func() {
		if latchArmed {
			return
		}
		maybeSetGuardLatch(cfg, agentID)
		latchArmed = true
	}

	token := strings.TrimSpace(os.Getenv("AGENTCHUTE_SERVE_TOKEN"))
	recordOutput := token != "" && !noArchive
	var written []string
	if recordOutput {
		if err := op.UpdateReceiveCompletion(cfg, agentID, token, nil); err != nil {
			return fmt.Errorf("invalidate receive/output completion: %w", err)
		}
	}
	emit := func(ev op.Event) error {
		switch {
		case ev.Message != nil:
			setLatch()
			if err := renderClaimedMessage(out, agentID, *ev.Message, now); err != nil {
				return err
			}
			if recordOutput {
				written = append(written, ev.Message.Filename)
			}
		case ev.Note != nil:
			return renderOpNote(out, *ev.Note)
		case ev.Owed != nil:
			// C19: print-only. The explicit, human-triggered prune command is
			// what actually removes an obligation.
			//
			// This hint is the exact text #174 was about: `check` arms the guard
			// latch and then prints a command the latch used to deny, so a lane
			// following its own tooling's advice hit a wall every time. The guard
			// now exempts `clean --owed`, and guardStaleOwedHintCommand is what
			// keeps the two in step — a row feeds this same string to the guard
			// and asserts it is allowed, so changing either side alone fails.
			_, err := fmt.Fprintf(out, "stale reply obligation (%s, expired %s ago) — prune with: %s\n",
				ev.Owed.Ref, now.Sub(ev.Owed.By).Round(time.Second), guardStaleOwedHintCommand(agentID))
			return err
		}
		return nil
	}

	// GATE 5 — two-phase consume (claim → commit). `check` is phase 1: it
	// CLAIMS (moves inbox -> .claimed) and DISPLAYS, but does NOT archive. The
	// separate `ack` verb is phase 2 (COMMIT/archive). The real bug this fixes:
	// the CLI prints and EXITS, then the model acts AFTER check returns — so
	// archiving DURING check (the old behavior) is at-most-once for the WORK. A
	// crash between claim and ack now RE-DELIVERS (at-least-once); handlers must
	// be idempotent.
	if budgetBytes <= 0 {
		budgetBytes = -1 // the op's "no budget"; 0 there means the default
	}
	// The serve token fences the claim as it already fences send: a process
	// whose env belongs to another runner may not claim a live lane's mail.
	claimReq := op.ClaimReq{Limit: limit, BudgetBytes: budgetBytes, NoArchive: noArchive, ServeToken: os.Getenv("AGENTCHUTE_SERVE_TOKEN")}
	var sum op.ClaimSummary
	if cfg.Remote != nil {
		session, openErr := openRemoteOneShot(cfg, agentID)
		if openErr != nil {
			return openErr
		}
		defer session.Close()
		sum, err = session.Check(claimReq, emit)
	} else {
		sum, err = op.Claim(cfg, op.Context{ActorID: agentID}, claimReq, emit)
	}
	// Arm on residue EXISTENCE, not only on a rendered message, and do it
	// before returning any error: claimed-but-unacked mail whose body cannot be
	// read (a permissions change, or residue past MaxInboxMessageBytes — the
	// hand-protocol path writes inbox files directly) still leaves this lane
	// holding it, which is exactly the state the latch covers. Emitting arms
	// earlier and per-message, so this is a no-op on every path that displayed
	// anything.
	if sum.Redelivered > 0 || hubclient.ClaimedHeld(err) {
		setLatch()
	}
	if err != nil {
		if errors.Is(err, op.ErrNotRegistered) {
			return hubAgentNotRegisteredError(agentID)
		}
		return err
	}
	if recordOutput {
		set := loop.ReceiveSetOf(written)
		return op.UpdateReceiveCompletion(cfg, agentID, token, &set)
	}
	return nil
}

type checkOutput struct{ io.Writer }

func (w checkOutput) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if n != len(p) && err == nil {
		err = io.ErrShortWrite
	}
	return n, err
}

func renderOpNote(out io.Writer, note op.NoteEvent) error {
	if note.Level == op.NoteWarn {
		_, err := fmt.Fprintf(os.Stderr, "warning: %s\n", note.Msg)
		return err
	}
	_, err := fmt.Fprintln(out, note.Msg)
	return err
}

// renderClaimedMessage prints one consumed message: the C18 age banner when it
// is older than oldMailBannerAfter, the header, the sanitized body, and the
// copyable reply ref when a reply is required.
func renderClaimedMessage(out io.Writer, agentID string, ev op.MessageEvent, now time.Time) error {
	stamp, err := time.Parse(time.RFC3339Nano, ev.Stamp)
	if err != nil {
		stamp = time.Time{}
	}
	msg := loop.Message{Filename: ev.Filename, Sender: ev.Sender, Timestamp: stamp}
	if err := printConsumedBody(out, msg, ev.Body, ev.Redelivered, now); err != nil {
		return err
	}
	if ev.ReplyRequired && ev.ReplyRef != "" {
		_, err := fmt.Fprintf(out, "reply-required: reply with `agentchute send --from %s --to %s --reply-to %s ...`\n\n", agentID, ev.Sender, ev.ReplyRef)
		return err
	}
	return nil
}

// maybeSetGuardLatch sets agentID's guard latch for the current guarded
// session (v2.5 plan A7/C23), or no-ops when the guard is disabled for this
// process (resolveGuardSession returns ""). A write failure is surfaced as a
// warning, not a hard error: check's job is delivering mail, and the guard is
// defense-in-depth — a failed latch write must not itself block delivery.
func maybeSetGuardLatch(cfg *loop.Config, agentID string) {
	session := resolveGuardSession()
	if session == "" {
		return
	}
	if err := loop.SetGuardLatch(cfg, agentID, session); err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to set guard latch: %v\n", err)
	}
}

// printConsumedBody prints the C18 age banner (v2.5 plan A3) above the
// header when msg is older than oldMailBannerAfter, then the header and body
// exactly as before. The banner is program-generated text (never peer
// content), so it is printed directly and is NOT run through
// sanitizeControlBytes — only the message body needs that treatment.
func printConsumedBody(out io.Writer, msg loop.Message, content []byte, redelivered bool, now time.Time) error {
	if age := messageAge(msg, now); age > oldMailBannerAfter {
		if _, err := fmt.Fprintf(out, "[!] STALE: sent %s, %s ago — this is history, not a live instruction; confirm with %s before acting on it.\n",
			msg.Timestamp.UTC().Format("2006-01-02"), humanAge(age), msg.Sender); err != nil {
			return err
		}
	}
	nonce := checkFrameNonce()
	var err error
	if redelivered {
		_, err = fmt.Fprintf(out, "---- %s [REDELIVERED — uncommitted from a prior turn; `agentchute ack` to commit] [frame %s] ----\n", msg.Filename, nonce)
	} else {
		_, err = fmt.Fprintf(out, "---- %s [frame %s] ----\n", msg.Filename, nonce)
	}
	if err != nil {
		return err
	}
	// The filename is the authenticated sender (§6.1); a frontmatter `from`
	// that disagrees is a forgery attempt that send now refuses — a file that
	// still carries one came in by hand or from an older peer, so say so
	// loudly, above the body (opus-xhigh S1).
	// The claimed value is printed QUOTED and capped, as one physical line: a
	// quoted frontmatter scalar decodes escapes, so it can carry real line
	// breaks, control bytes and Unicode separators (gate reviews of #215).
	if claimed := op.ClaimedSenderMismatch(content, msg.Sender); claimed != "" {
		if _, err := fmt.Fprintln(out, op.SenderMismatchWarning(claimed, msg.Sender)); err != nil {
			return err
		}
	}
	if err := printFramedBody(out, content); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "==== end of %s [frame %s] ====\n\n", msg.Filename, nonce)
	return err
}

// checkFramePrefix opens every body line; a body cannot contain a line that
// starts at column 0, so nothing inside it parses as a header, a delimiter,
// a reply-required hint or a CLAIMED note.
const checkFramePrefix = op.FramePrefix

// printFramedBody prints a peer-controlled body with every line prefixed by
// checkFramePrefix: op.FramedBodyLines is the one definition of those lines,
// shared with Claim's byte budget.
func printFramedBody(out io.Writer, content []byte) error {
	for _, line := range op.FramedBodyLines(content) {
		if _, err := fmt.Fprint(out, checkFramePrefix, line, "\n"); err != nil {
			return err
		}
	}
	return nil
}

// frameNonce is one random value per check invocation, carried by the begin
// and end delimiters of every rendered body: a body can imitate a delimiter's
// shape but cannot know the nonce (and its lines are prefixed anyway).
var (
	frameNonceOnce sync.Once
	frameNonce     string
)

func checkFrameNonce() string {
	frameNonceOnce.Do(func() {
		var b [6]byte
		if _, err := rand.Read(b[:]); err != nil {
			frameNonce = fmt.Sprintf("%d", time.Now().UnixNano())
			return
		}
		frameNonce = hex.EncodeToString(b[:])
	})
	return frameNonce
}

// sanitizeControlBytes strips C0/C1 control code points from peer-controlled
// text before it reaches a raw terminal; see op.SanitizeControlBytes.
func sanitizeControlBytes(s string) string { return op.SanitizeControlBytes(s) }

func checkUsage(err error) error {
	return fmt.Errorf("%w\nusage: agentchute check [--as <agent-id>] [--vendor <v>] [--control-repo <path>] [--loop-dir <path>] [--no-archive] [--limit <n>] [--budget-bytes <n>]\n  check CLAIMS + displays (at-least-once); run `agentchute ack` to commit (archive).", err)
}
