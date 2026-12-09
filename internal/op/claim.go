package op

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

// DefaultClaimBudgetBytes bounds the rendered bytes one `check` claims (C1).
// Every harness truncates tool output, and some cut the MIDDLE: codex 0.161
// keeps 10,000 tokens (~40 KB) with the middle removed, Claude Code inlines
// ~30,000 chars and past that hands the model a 2,000-char preview. A message
// the model never saw must never be archived as handled, so a batch has to fit
// INSIDE the smallest window with room for the residue redelivered ahead of it
// and the status lines around it: 12 KiB rendered is ~3k tokens, a third of
// the tightest budget. The runner re-cues while the inbox is non-empty, so a
// batch that stops early costs one more check, never a message.
const DefaultClaimBudgetBytes = 12 << 10

// renderedMessageOverhead is an UPPER bound on what the CLI renderer adds
// around one framed body, per message: the stale banner (~150 bytes incl. the
// sender), the begin delimiter with its REDELIVERED marker and frame nonce
// (~110 bytes + filename), the end delimiter (~40 bytes + filename), the
// blank-line framing, the reply-required command line (~80 bytes + agent id +
// sender + the reply ref, which is the filename plus the recipient id), and
// the budget status line itself. The framed body and a sender-mismatch
// warning are counted exactly, from the renderer's own rules (display.go). The recipient id appears twice in the reply line
// (`--from <id>` and `to-<id>_` in the ref) and agent ids have no length cap,
// so it is counted twice explicitly. Bounded generously per filename because the ids inside
// the ref and header scale with it; a cli test (TestCheckBudgetBoundCoversRenderer)
// pins that the real renderer never exceeds the estimate.
const renderedMessageOverhead = 640

func renderedSize(recipient string, msg loop.Message, content []byte) int {
	// Exact for the framed body — every line the renderer prints, U+2028 and
	// U+2029 breaks included, each with its prefix — and for the bounded
	// sender-mismatch warning (gate reviews of #215); the rest is the bound.
	size := FramedBodySize(content)
	if claimed := ClaimedSenderMismatch(content, msg.Sender); claimed != "" {
		size += len(SenderMismatchWarning(claimed, msg.Sender)) + 1
	}
	return size + 4*len(msg.Filename) + 2*len(recipient) + renderedMessageOverhead
}

// ClaimReq is `check`'s state half. Limit 0 means no limit; BudgetBytes 0
// means DefaultClaimBudgetBytes and a negative value lifts the budget;
// NoArchive is the dry run — display in place, no claim, no quarantine, no
// owed discharge.
//
// ServeToken is the caller's AGENTCHUTE_SERVE_TOKEN, and Unfenced skips the
// consume fence; see consumeFence.
type ClaimReq struct {
	Limit       int    `json:"limit,omitempty"`
	BudgetBytes int    `json:"budget_bytes,omitempty"`
	NoArchive   bool   `json:"no_archive,omitempty"`
	ServeToken  string `json:"serve_token,omitempty"`
	Unfenced    bool   `json:"-"`

	beforeMutation func() // test-only, invocation-scoped
}

func (r ClaimReq) budget() int {
	if r.BudgetBytes == 0 {
		return DefaultClaimBudgetBytes
	}
	return r.BudgetBytes
}

// quarantineUnreadable is C2: a file ReadFileLimit refused — over
// MaxInboxMessageBytes, or unreadable — is quarantined like a malformed
// filename (§11.1) instead of stopping every future check at it. Under the
// dry run it is only reported. A quarantine that itself fails returns an
// error: the caller stops claiming, and what it already claimed stays claimed.
// The move itself runs under the consume fence (fenced), like every other
// quarantine and claim (#211).
func quarantineUnreadable(cfg *loop.Config, agentID string, msg loop.Message, readErr error, noArchive bool, now time.Time, fenced func(func() error) error, sum *ClaimSummary, emit func(Event) error) error {
	if noArchive {
		return emit(NewNoteEvent(NoteWarn, fmt.Sprintf("%s cannot be read (%v); --no-archive suppressed quarantine (AgentChute reference §11.1 Enforcement action)", msg.Filename, readErr)))
	}
	var quarantined string
	var qerr error
	if ferr := fenced(func() error {
		quarantined, qerr = loop.QuarantineInboxFile(msg.Path, cfg.MalformedDir(), agentID, now)
		return nil
	}); ferr != nil {
		return ferr
	}
	if qerr != nil {
		return fmt.Errorf("read message %s: %v; quarantine also failed: %w — nothing further claimed", msg.Path, readErr, qerr)
	}
	sum.Quarantined++
	return emit(NewNoteEvent(NoteWarn, fmt.Sprintf("quarantined %s (unreadable or over %d bytes: %v) -> %s", msg.Filename, loop.MaxInboxMessageBytes, readErr, quarantined)))
}

// ClaimSummary is counts only (D2). Everything unbounded left as events.
type ClaimSummary struct {
	Claimed int `json:"claimed"`
	// Redelivered counts the uncommitted residue this claim FOUND, taken from
	// the listing before any body is read — NOT the number of messages actually
	// re-delivered to the caller. The two are identical on every successful
	// path and diverge only when a residue read fails, where the count is what
	// tells the caller it is holding claimed mail and must arm its guard latch
	// (§6.6/E1) even though no MessageEvent was ever emitted.
	//
	// This field becomes the wire's `check-ok.redelivered`, so M3 must decide
	// whether that keeps the found-not-delivered meaning or splits in two,
	// rather than assuming it counts messages the client received
	// (opus-xhigh, PR #148 gate; tracked on the M3 hand-off).
	Redelivered int `json:"redelivered"`
	Quarantined int `json:"quarantined"`
	OwedExpired int `json:"owed_expired"`
}

// Claim is the state half of `check`: quarantine protocol violations,
// re-deliver uncommitted residue, then CLAIM (inbox -> .claimed) and emit each
// message one at a time. It never archives — that is Ack, phase 2.
//
// Order is `cmdCheck`'s exact order, and it is load-bearing: the three stdout
// status lines are emitted as NoteInfo events AT their production points
// (the limit line lands between two messages; the CLAIMED line lands before
// the expired-obligation events), so a renderer driven from this stream — local
// or remote — cannot silently reorder them the way one driven from the summary
// would.
//
// Nothing accumulates: one body is held at a time. An emit error aborts the op
// after the current event; already-claimed residue is redelivered by the next
// check (§4.5.2).
func Claim(cfg *loop.Config, ctx Context, req ClaimReq, emit func(Event) error) (ClaimSummary, error) {
	var sum ClaimSummary
	agentID := ctx.ActorID
	now := time.Now().UTC()

	// v0.2.1 enforced enrollment (§5.3): check is an active agent command — it
	// archives, quarantines and notifies, all of which imply enrollment.
	if err := requireRegistered(cfg, agentID); err != nil {
		return sum, err
	}
	// The dry run stays the read-only peek an operator can always take.
	if !req.NoArchive {
		if err := consumeFence(cfg, agentID, req.ServeToken, req.Unfenced, now); err != nil {
			return sum, err
		}
	}

	// Every mutation below re-checks that fence under the agent lock; the read
	// above is only the early refusal (fencedMutation).
	fenced := func(mutate func() error) error {
		return fencedMutation(cfg, agentID, req.ServeToken, req.Unfenced, req.beforeMutation, mutate)
	}

	inboxDir := cfg.AgentInboxDir(agentID)
	msgs, skipped, err := loop.ListInboxMessagesWithSkipped(inboxDir)
	if err != nil {
		return sum, fmt.Errorf("list inbox: %w", err)
	}

	claimedDir := cfg.AgentClaimedDir(agentID)

	// FIRST: uncommitted residue from a crashed/un-acked prior turn. These were
	// CLAIMED but never COMMITTED; re-deliver so the agent re-acts.
	redelivered, malformedHeld, rerr := loop.ListClaimedMessagesWithSkipped(claimedDir)
	if rerr != nil {
		return sum, fmt.Errorf("list claimed residue: %w", rerr)
	}
	skipped = append(skipped, malformedHeld...)

	// §11 protocol enforcement on filenames. Enforcement is a state mutation
	// (file moves), so --no-archive reports and skips it.
	if !req.NoArchive {
		for _, name := range skipped {
			var quarantined string
			var qerr error
			if ferr := fenced(func() error {
				quarantined, qerr = loop.QuarantineInboxFile(filepath.Join(inboxDir, name), cfg.MalformedDir(), agentID, now)
				return nil
			}); ferr != nil {
				return sum, ferr
			}
			if qerr != nil {
				if eerr := emit(NewNoteEvent(NoteWarn, fmt.Sprintf("failed to quarantine %s: %s", OneLine(name, peerNameMaxRunes), OneLine(qerr.Error(), 4*peerNameMaxRunes)))); eerr != nil {
					return sum, eerr
				}
				continue
			}
			sum.Quarantined++
			if eerr := emit(NewNoteEvent(NoteWarn, fmt.Sprintf("quarantined %s (malformed filename, AgentChute reference §6.1 Message identity & ordering) -> %s", OneLine(name, peerNameMaxRunes), OneLine(quarantined, peerNameMaxRunes*2)))); eerr != nil {
				return sum, eerr
			}
		}
	} else if len(skipped) > 0 {
		msg := fmt.Sprintf("%d malformed filename(s) in inbox (AgentChute reference §6.1 Message identity & ordering); --no-archive suppressed quarantine (AgentChute reference §11.1 Enforcement action):", len(skipped))
		for _, name := range skipped {
			msg += "\n  " + OneLine(name, peerNameMaxRunes)
		}
		if eerr := emit(NewNoteEvent(NoteWarn, msg)); eerr != nil {
			return sum, eerr
		}
	}

	// Counted from the LISTING, before any body is read, and load-bearing on
	// the error path: the guard latch is armed by residue EXISTING, not by a
	// message being displayed (§6.6/E1 — the lane holds claimed-but-unacked
	// mail whether or not its bytes could be rendered). The latch is local, so
	// the CLI arms it; this count is how the seam tells it there is residue at
	// all when the read below fails and no MessageEvent is ever emitted.
	sum.Redelivered = len(redelivered)
	// Residue counts toward the budget: a same-session re-check (#206) renders
	// every uncommitted message again, so new claims come out of what is left.
	budget := req.budget()
	used := 0
	for _, msg := range redelivered {
		content, err := loop.ReadFileLimit(msg.Path, loop.MaxInboxMessageBytes)
		if err != nil {
			// Residue past the size cap can never be displayed: quarantine it
			// (C2). Any other read failure may be transient and the lane is
			// already holding the message, so the W6 contract stands: error,
			// claimed-held, and the next check retries it.
			var tooLarge *loop.FileTooLargeError
			if !errors.As(err, &tooLarge) {
				return sum, fmt.Errorf("read claimed message %s: %w", msg.Path, err)
			}
			if qerr := quarantineUnreadable(cfg, agentID, msg, err, req.NoArchive, now, fenced, &sum, emit); qerr != nil {
				return sum, qerr
			}
			continue
		}
		if err := emitMessage(emit, agentID, msg, content, true); err != nil {
			return sum, err
		}
		used += renderedSize(agentID, msg, content)
		// The residue path discharges even under --no-archive, exactly as
		// today: the shipped loop calls displayConsumed (not the read-only
		// variant) for redelivered mail regardless of the flag.
		if err := dischargeOwed(cfg, agentID, msg, content, emit); err != nil {
			return sum, err
		}
	}

	// The empty-inbox line does NOT return early: it falls through to the
	// (no-op) claim loop and on to the expired-obligation report, which a
	// returning agent with no new mail still needs.
	if len(msgs) == 0 && len(redelivered) == 0 {
		if err := emit(NewNoteEvent(NoteInfo, "(inbox empty)")); err != nil {
			return sum, err
		}
	}

	batch := 0 // NEW messages claimed/displayed by this loop; the first is always taken
	for i, msg := range msgs {
		if req.Limit > 0 && sum.Claimed >= req.Limit {
			line := fmt.Sprintf("(reached limit of %d; %d more pending)", req.Limit, len(msgs)-i)
			if err := emit(NewNoteEvent(NoteInfo, line)); err != nil {
				return sum, err
			}
			break
		}
		content, err := loop.ReadFileLimit(msg.Path, loop.MaxInboxMessageBytes)
		if err != nil {
			if qerr := quarantineUnreadable(cfg, agentID, msg, err, req.NoArchive, now, fenced, &sum, emit); qerr != nil {
				return sum, qerr
			}
			continue
		}
		// C1: stop BEFORE claiming a message the rendered batch cannot hold.
		// The first message of a batch is always taken, so a body larger than
		// the whole budget is delivered rather than starved.
		if budget > 0 && batch > 0 && used+renderedSize(agentID, msg, content) > budget {
			line := fmt.Sprintf("(reached budget of %d bytes; %d more pending)", budget, len(msgs)-i)
			if err := emit(NewNoteEvent(NoteInfo, line)); err != nil {
				return sum, err
			}
			break
		}
		used += renderedSize(agentID, msg, content)
		batch++

		// §11 enforcement on frontmatter. Body-only messages pass through.
		// Quarantine is a state mutation, so --no-archive suppresses it.
		if verr := loop.ValidateMessageFrontmatter(content); verr != nil {
			if req.NoArchive {
				sum.Claimed++
				if eerr := emit(NewNoteEvent(NoteWarn, fmt.Sprintf("%s has malformed frontmatter (%v); --no-archive suppressed quarantine (AgentChute reference §11.1 Enforcement action)", msg.Filename, verr))); eerr != nil {
					return sum, eerr
				}
				continue
			}
			var quarantined string
			var qerr error
			if ferr := fenced(func() error {
				quarantined, qerr = loop.QuarantineInboxFile(msg.Path, cfg.MalformedDir(), agentID, now)
				return nil
			}); ferr != nil {
				return sum, ferr
			}
			if qerr != nil {
				sum.Claimed++
				if eerr := emit(NewNoteEvent(NoteWarn, fmt.Sprintf("%s has malformed frontmatter but quarantine failed: %v", msg.Filename, qerr))); eerr != nil {
					return sum, eerr
				}
				continue
			}
			sum.Claimed++
			sum.Quarantined++
			if eerr := emit(NewNoteEvent(NoteWarn, fmt.Sprintf("quarantined %s (malformed frontmatter, AgentChute reference §6.4 Message envelope: %v) -> %s", msg.Filename, verr, quarantined))); eerr != nil {
				return sum, eerr
			}
			continue
		}

		if req.NoArchive {
			// Dry run: emit in place, do NOT claim/move, and do NOT discharge
			// (ClearOwed is a state mutation too).
			sum.Claimed++
			if err := emitMessage(emit, agentID, msg, content, false); err != nil {
				return sum, err
			}
			continue
		}

		// CLAIM (phase 1): move inbox -> .claimed, then emit from the claimed
		// copy. NO archive — that is `ack`, phase 2.
		if err := fenced(func() error {
			claimedPath, cerr := loop.ClaimMessage(msg, claimedDir)
			if cerr != nil {
				return fmt.Errorf("claim message %s: %w", msg.Filename, cerr)
			}
			msg.Path = claimedPath
			return nil
		}); err != nil {
			return sum, err
		}
		sum.Claimed++
		if err := emitMessage(emit, agentID, msg, content, false); err != nil {
			return sum, err
		}
		if err := dischargeOwed(cfg, agentID, msg, content, emit); err != nil {
			return sum, err
		}
	}

	if !req.NoArchive && sum.Claimed > 0 {
		if err := emit(NewNoteEvent(NoteInfo, "note: messages CLAIMED (at-least-once), not yet archived. Run `agentchute ack` to commit; a crash before ack re-delivers them.")); err != nil {
			return sum, err
		}
	}

	// C19: this agent's own expired reply obligations, reported for pruning —
	// never auto-removed. Deliberately AFTER the claim loop: a reply consumed
	// by THIS turn can discharge the very obligation being offered.
	owed, oerr := loop.LoadOwedLedger(cfg, agentID)
	if oerr != nil {
		if err := emit(NewNoteEvent(NoteWarn, fmt.Sprintf("owed-reply ledger is corrupt or unreadable; inspect `state/%s/owed.json`", agentID))); err != nil {
			return sum, err
		}
		return sum, nil
	}
	if n := len(owed.Retired); n > 0 {
		if err := emit(NewNoteEvent(NoteWarn, loop.RetiredOwedWarning(n))); err != nil {
			return sum, err
		}
	}
	for _, e := range owed.ExpiredOwed(now) {
		sum.OwedExpired++
		if err := emit(NewOwedEvent(owedEventOf(e))); err != nil {
			return sum, err
		}
	}
	return sum, nil
}

// requireRegistered is the enforced-enrollment preflight shared by the active
// actor-scoped ops. ONE sentinel; each CLI call site keeps its own wording.
func requireRegistered(cfg *loop.Config, agentID string) error {
	if _, err := os.Stat(cfg.AgentRegistrationPath(agentID)); err != nil {
		if os.IsNotExist(err) {
			return ErrNotRegistered
		}
		return fmt.Errorf("stat own registration: %w", err)
	}
	return nil
}

// emitMessage builds and emits one MessageEvent, including the precomputed
// reply ref a reply must echo when the message is reply_required.
func emitMessage(emit func(Event) error, agentID string, msg loop.Message, content []byte, redelivered bool) error {
	fm := loop.ParseMessageFrontmatter(content)
	ev := MessageEvent{
		Filename:      msg.Filename,
		Sender:        msg.Sender,
		Stamp:         msg.Timestamp.UTC().Format(time.RFC3339Nano),
		Redelivered:   redelivered,
		ReplyRequired: frontmatterReplyRequired(fm),
		Body:          content,
	}
	if ev.ReplyRequired {
		ev.ReplyRef = replyRef(agentID, msg.Filename)
	}
	return emit(NewMessageEvent(ev))
}

// dischargeOwed is the asker-side owed flip: if this message is a reply that
// references one of OUR outstanding asks, clear that obligation. ClearOwed
// only touches OUR ledger and only removes a matching key; the ref must name
// us as asker AND the reply must come from the agent that owed it, so a third
// party cannot clear an obligation by echoing someone else's ref. Idempotent,
// so re-display is safe.
func dischargeOwed(cfg *loop.Config, agentID string, msg loop.Message, content []byte, emit func(Event) error) error {
	fm := loop.ParseMessageFrontmatter(content)
	ref := strings.TrimSpace(fm["in_reply_to"])
	if ref == "" {
		return nil
	}
	if key, ok := loop.ParseTsRef(ref); ok && key.From == agentID && msg.Sender == key.To {
		if err := loop.ClearOwed(cfg, agentID, key); err != nil {
			return emit(NewNoteEvent(NoteWarn, fmt.Sprintf("failed to clear owed obligation %s: %v", ref, err)))
		}
	}
	return nil
}

// replyRef returns the copyable in_reply_to ref a reply to filename must
// carry, in the message's own filename identity form, or "" when the filename
// carries no parseable identity (the renderer then prints nothing).
func replyRef(agentID, filename string) string {
	if id, ok := loop.ParseTsFilename(filename); ok {
		id.To = agentID
		return id.RefString()
	}
	return ""
}

func frontmatterReplyRequired(fm map[string]string) bool {
	return strings.ToLower(strings.TrimSpace(fm["reply_required"])) == "true"
}

func owedEventOf(e loop.OwedEntry) OwedEvent {
	return OwedEvent{
		To:         e.To,
		From:       e.From,
		Stamp:      e.Stamp,
		Suffix:     e.Suffix,
		By:         e.By,
		RecordedAt: e.RecordedAt,
		Ref:        e.Key().RefString(),
	}
}

// UpdateReceiveCompletion protects each local record update with the existing
// owner fence. On remote lanes this record lives in the client shadow. The hub
// independently fences its mailbox mutations on the session's serve token.
func UpdateReceiveCompletion(cfg *loop.Config, id, token string, set *loop.ReceiveSet) error {
	return fencedMutation(cfg, id, token, false, nil, func() error {
		if set == nil {
			return loop.InvalidateReceiveCompletion(cfg, id)
		}
		return loop.SaveReceiveCompletion(cfg, id, token, *set)
	})
}
