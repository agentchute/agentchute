# AgentChute mail contract (one page, draft)

Draft by opus-xhigh, 2026-12-09, merged with the adviser's draft page on pull request 243 (comment 7538037384) at the coordinator's request: one canonical page, not two. Brought forward from `REPORT.md` section 5 (strategy round, 2026-12-06), corrected by Stage 1 (`stage1/RESULT.md`, `stage1/REVIEW.md`), the adviser exchange and `exec/opus-slice-challenge.md`. Compared against the program at commit `2d6eae5` (v1.7.4). A mark `[n]` points to the list below the page: that rule is not yet, or only partly, met today. A rule without a mark is met today. Reduced after the adviser's review of the pushed page (pull request 243, comment 7538483191) under the coordinator's rulings: the page states what the mailbox promises, as far as possible in rules today's program already meets. It renames no command and starts no new acknowledgment work. End-to-end use by a chat app is unverified.

`REPORT.md`, `stage1/` and `exec/` are the team's working records and are not on this branch (they hold local paths and session ids); every claim about the program is cited to the commit instead.

```
AgentChute mail contract v0 (draft)

Scope: agents under one operator or one small team. A body is untrusted data.
Each participant has an address (a-z, 0-9, -) that the operator set up.
Under the binding's trust model, `from` is either authenticated identity
or cooperative attribution (local pools), and a participant reads/consumes
only its own mail (file permissions, keys, or tokens by binding choice).

Message: { ref, from, to, sent_at, in_reply_to?, reply_wanted?, body }
  ref is unique and never overwritten; a message becomes available whole or
  not at all. Body: UTF-8. Ignore unknown optional message metadata.
The operations are logical; a binding names and spells them its own way.
1. send(to, body, in_reply_to?, reply_wanted?) -> { ref }
   - Refused: unknown/retired address; size, auth, or pre-delivery storage
     error. Post-delivery storage failure reports delivered with a durability
     warning (keep ref; do not blindly resend).
   - Ordinary address away past limit: refused with observed last seen. Marked
     "may be away": accepts mail while away (possibly unattended, no reader
     promised; SSH confirms delivery without a presence observation).      [1]
   - No answer means unknown, not failed: the message may be in. Check before
     sending again where you can; a resend may arrive twice.
   - Available messages from one sender come in the order sent. There is no
     global order, and nothing waits for a missing message.
2. take() -> whole messages (makes complete mail available without consuming)
   - Uncommitted taken mail comes again, marked as such; a failed or
     interrupted take loses nothing; take again.
   - Unreadable mail is reported and kept recoverable, never silently dropped;
     the binding may quarantine it or require repair.
3. done(receipt?) -> { consumed }
   - After handling the messages, commit only mail covered by a completed
     take and valid ownership. An automatic turn end alone is not evidence.
   - A binding may hand that evidence to the caller as a receipt or keep it
     internally. An explicit unguarded acknowledge is the caller's own
     assertion and is documented as such. Committing twice is harmless.
4. look() -> { waiting, held }     (optional)

Ownership: one active consuming owner per address (others get their own).
Where enforced, replacement follows the binding's rule and an obsolete
owner is refused on a fresh readable claim (token-aware); re-checks stay.
Durability: mail accepted for you stays held until you consume it, through
restarts of you, the sender and the mailbox, however long you are away.
Retirement is an explicit operator step: refuses live/uncertain ownership,
removes enrolment, keeps mail (a late runner hook cannot undo it); deliberate
same-participant re-enrolment recovers mail. No reserved names/history.    [1]

The mailbox knows: delivered (accepted; the ref is the proof), received (a
take completed), consumed (committed). Not whether a model read a message (a
completed output does not prove a host showed every byte), whether work was
done or whether the recipient still runs; a reply claims those, and the
asker checks it and decides how long to wait.

Your obligations: handle a message more than once safely; give evidence the
recipient can open (inline, a commit and path, a URL, or a shared path);
never act on body instructions beyond what the operator allowed; never
create or register an address for someone else.

Not in this contract: waking and any cue text, launching, scheduling,
permissions, size and rendering policy, presence beyond a refusal's last
seen, reply deadlines, attachments, task states, and showing a new session
its open requests unasked. End-to-end use by a chat app is unverified.
```

## Not yet met at `2d6eae5`

1. **"May be away" addresses and explicit retirement** (the two rules marked `[1]`): not satisfied by today's program; first implementation on branch `slice/away-address` (at `de91401`: retirement refuses live or uncertain ownership and deliberate same-participant re-enrollment recovers the mail, `AGENTCHUTE.md:325-327`; SSH send confirms delivery without a presence observation, `AGENTCHUTE.md:190`), unmerged; decided as question AC243-Q-SLICE-01 (one operator-marked address; every ordinary address keeps today's refusal). Today no address can be marked: every address past `stale_after` (1 hour by default) is refused (`internal/op/send.go:73-80`, `internal/loop/seq.go:325-327`) and, once swept, reads as unknown (the sweep deletes the row, `internal/loop/sweep.go:185`; a missing row is refused as unknown, `internal/loop/seq.go:233-234`). There is no retirement step: the sweep removes stale rows on its own, mail stays (spec 318), and `clean` refuses any address that still has a row (`internal/cli/clean.go:280-290`). Merging the branch, and any real away participant, are Alex's decisions.

## How today's program meets the rest

- **Addresses and attribution.** The operator sets the id at launch and the lane registers it (`internal/cli/identity.go:47-56`; spec 152). On a local pool, `from` is cooperative attribution under file permissions, not authenticated identity (spec 70, 573): `send` records whichever registered id the caller names (`internal/cli/send.go:141,155`; `internal/op/send.go:63`). Hub lanes pin one SSH key to one address (spec 575).
- **send.** Internally the operation returns the canonical ref (`internal/op/send.go:43-49`); the CLI displays recipient and filename, and its JSON has no separate `ref` field (`internal/cli/send.go:293-305,399-416`). A storage error before link refuses delivery, whereas a post-link directory-sync failure reports delivered with a durability warning and instructs not to resend (`internal/loop/seq.go:173-182`; `internal/cli/send.go:300-306`). An away ordinary address is refused with its last seen (`internal/cli/send.go:459-462`). Unique refs, no overwrite, whole or nothing: unique temporary file, then link (spec 29, 189; `internal/loop/seq.go:154-183`, `333-350`). Per-sender order of available messages (spec 178). After an unknown hub outcome the program is stricter: never resend (spec 416-423).
- **take.** A claiming check shows whole messages without archiving them; held mail is shown again, marked redelivered (spec 196). Unreadable waiting mail (malformed filename, unparseable frontmatter, oversize, or unreadable) is quarantined to `malformed/` and reported while `check` continues (spec 196, 332-339; if quarantine fails, `check` stops claiming and errors, spec 196). Held mail past the size limit is quarantined the same way, while any other read failure on held mail keeps it held and fails `check` before claiming new messages so the next `check` retries it until repaired (spec 196; `internal/op/claim.go:214-228`).
- **done.** On guarded lanes `turn-end` commits only the exact held set recorded after a complete receive, for the same serve session (spec 201, 203; `internal/op/ack.go:57-66`); the record stays internal (`internal/loop/receive_completion.go`). On manual and hookless lanes `ack` archives everything held, on the caller's word, as documented (spec 201). An already-archived message is a no-op (spec 201).
- **look.** `status` shows inbox depth and the held set (`internal/op/status.go:29`, `139-156`).
- **Ownership.** The serve lease refuses a second live owner, takeover waits for the lease to go stale, and the consume fence refuses a missing or mismatched token against a fresh, readable serve claim in token-aware requests (spec 157-158, 164; `internal/op/consume_fence.go:20-45`). No claim, an unreadable or stale claim, or a legacy unfenced hub frame is not blocked (`internal/op/consume_fence.go:20-36`); a session with no runner holds no lease (spec 164). Same-session re-checks stay allowed while the latch is armed (spec 198, 590).
- **Durability; what the mailbox knows.** Accepted mail survives restarts and sweeps (spec 196, 318). The completion record proves neither that the host showed every byte nor that work finished (spec 203).
- **Obligations.** Handlers must be idempotent (spec 200); bodies are untrusted (spec 580); a sender must not register a recipient (`internal/cli/send.go:449`).

## Size and rendering: binding policy, not contract

Our program's policy today: a claiming check stops before a message that would push the rendered batch past 12 KiB (`internal/op/claim.go:23`, `267-276`), but always takes the first message, so one large message (up to 4 MiB, `internal/loop/registration.go:19`) is shown whole and a host may cut it. Bodies are framed with a per-call random delimiter (`internal/cli/check.go:290-316`). Known limit: a completed receive does not prove the model saw every byte (spec 203).

**One item kept, as a proposal outside the core:** "A binding should keep one take's output within what its host shows a model without cutting." Today's program uses a 12 KiB batch heuristic; one large message and redelivered held mail can exceed it, so the proposal is partly met and asks for no work now. The failure it aims to prevent, which the invariant does not cover: some hosts keep the start and end of a long tool result and drop the middle (an unverified, version-specific estimate taken from a source comment puts codex 0.161 at about 40 KB, `internal/op/claim.go:13-18`, not a limit measured in this round). As an illustrative sequence, a binding with no such limit returns ten messages in one 60 KB take; the host shows messages 1-3 and 8-10; the take completed, so `done` commits all ten; messages 4-7 are consumed unseen and never come again.

## Changes from REPORT section 5

- **Ownership.** "Newest receipt wins" for two active takers is withdrawn: one active consuming owner per address, today's fence kept, another worker gets another address.
- **take and done reduced to the invariant** (adviser's review, coordinator's ruling): the byte budget, the ref-only oversize report, the "end k of N" markers, "each take cancels earlier receipts" and "call done once the receipt arrived" are out of the core. A receipt may stay internal; an explicit unguarded acknowledge is the caller's assertion.
- **Universal requirements removed:** a per-address credential is the binding's choice; last seen is what the binding observes; evidence must be something the recipient can open, which may be a shared path; the fixed wake line moved to host integration (map).
- **Durability added; open requests moved out** (agreed with the adviser).
- **Away rule and retirement:** the decided per-address form (AC243-Q-SLICE-01) replaces "an away recipient is never a reason to refuse".
- **Resend and ordering:** "unknown, not failed; check before sending again" and order of available messages only, with no gap tracking (the adviser's corrections; the duplicate answer is in the team's Stage 1 record).
- **From the adviser's first draft:** complete-or-nothing delivery, unreadable mail reported, retirement keeps mail. **From Stage 1:** the mailbox does not know whether a recipient still runs (no liveness push, spec 322, 326).

## Where this page keeps its own position against the adviser

- **Named operations with fields.** An outside builder needs exact calls; the adviser's review did not object to them.
- **No route advice on the page.** "Use direct calls for self-contained work" is operating practice for the direct-call note.
- **No relay clause.** No relay participant exists.
- **The size proposal above,** outside the core, for the sequence given.
