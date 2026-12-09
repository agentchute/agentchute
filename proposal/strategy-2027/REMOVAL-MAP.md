# Removal map: today's mechanisms and where each belongs

Draft by opus-xhigh, 2026-12-09, beside `CONTRACT.md`; merged with the adviser's implementation table on pull request 243 (comment 7538037384). Every pointer is at commit `2d6eae5` (v1.7.4); "spec N" is line N of `AGENTCHUTE.md`. Places: **core** (on the one page), **host** (host integration: how one kind of host wakes, guards or commits), **reference** (our program only; another implementer need not copy it), **delete**. This is a map of text, not a code change: nothing below is removed from the program by this file.

`REPORT.md`, `stage1/` and `exec/` are the team's working records and are not on this branch (they hold local paths and session ids); every claim about the program is cited to the commit instead.

| Mechanism | Where | Place | Reason |
| --- | --- | --- | --- |
| Per-recipient inbox, recipient owns consumption | spec 27, 30 | core | The mailbox itself; becomes take and done. |
| Address grammar | spec 135; `internal/loop/inbox.go:499` | core | Kept as a-z, 0-9, -. |
| No-overwrite delivery, unique identity | spec 29, 180, 189; `internal/loop/seq.go:154-183`, `333-350` | core | The guarantee is on the page; the link mechanics stay ours. |
| Per-sender order of available messages | spec 178 | core | Askers rely on it; no gap tracking and no global order are added. |
| Claim, then archive (at-least-once) | spec 192-201; `internal/op/claim.go`, `internal/op/ack.go` | core | Named take and done(receipt) on the page as logical operations; `check` and `ack` keep their names. |
| Held mail redelivered first, marked | spec 196 | core | On the page as "comes again, marked"; showing it first is our program's order. |
| Byte budget per check | spec 196; `internal/op/claim.go:23`, `267-276` | reference | Size and rendering are binding policy; ours is 12 KiB with the first message always taken. Kept only as a proposal outside the core (CONTRACT.md). |
| Commit exactly the set a complete receive covered (the guarantee) | spec 201, 203; `internal/op/ack.go:57-66` | core | The page's done: commit only mail covered by a completed take and valid ownership; the receipt may stay internal; no selective acknowledge is planned. |
| Receive/output completion record (session, count, digest of the held set) | spec 203; `internal/loop/receive_completion.go` | reference | How our program represents the receipt; it stays inside the program and covers guarded lanes only; manual and hookless `ack` stays unprotected (next row). |
| Manual and hookless `ack` (unconditional) | spec 201; `internal/op/ack.go:46-75` | reference | Kept exactly as today: an explicit caller assertion that gains no guarded protection. |
| Envelope: `in_reply_to`, `reply_required` | spec 217-221 | core | Kept as in_reply_to and reply_wanted. |
| Ignore unknown fields | spec 240-241 | core | Forward compatibility. |
| Direct addressing, no broadcast | spec 253-254 | core | send names one recipient. |
| Bodies are untrusted data | spec 579-581 | core | First line of the page. |
| Fixed wake line, never content | spec 40, 279 | host | Moved off the page; the rule stands for host integration: injected text is a fixed line, never message content. |
| Accepted mail survives restarts and the sweep | spec 196, 318 | core | Agreed with the adviser: discoverable after a restart. |
| Stale-recipient refusal at send | `internal/op/send.go:60-81`; `internal/loop/seq.go:226-240`, `317-330`; spec 189 | core | Kept for ordinary addresses; skipped only for an operator-marked "may be away" address (AC243-Q-SLICE-01, branch `slice/away-address`, unmerged). |
| "A sender doesn't care whether the recipient is live" | spec 322 | delete | Contradicts spec 189 and the code. |
| Unknown recipient refused; "do not register on their behalf" | `internal/cli/send.go:435-450` | core | A sender cannot create an address; the wording stays ours. |
| Send body cap (4 MiB less headroom) | `internal/loop/registration.go:19-27`; `internal/cli/send.go:180-184` | reference | The 4 MiB numerical cap is our binding's policy; reporting oversize errors stays in the send guarantee. |
| File layout and discovery cascades | spec 75-129 | reference | The file store and the by-hand protocol stay as they are. |
| Timestamp grammar and per-sender floor | spec 28, 171-176; `internal/loop/floor.go`, `internal/loop/tsid.go` | reference | How the file store makes refs unique; through a door refs are opaque. |
| Legacy sequence-number grammar, read both | spec 182; `internal/loop/seq.go:54`, `75`; `internal/loop/inbox.go:44-52`, `171-205`, `225-237` | reference | Compatibility: spec 182 sets the earliest removal, not a deadline; kept until deliberately retired. |
| Frontmatter grammar | spec 225-238; `internal/loop/registration.go:303` | reference | Only a file writer needs it. |
| Quarantine of malformed or oversize files | spec 184, 332-339 | reference | Store hygiene. |
| Archive retention and clean-up line | spec 205-211 | reference | Housekeeping. |
| Backpressure note (dead inbox grows) | spec 213 | reference | Operator advice; also wrong while the refusal stands. |
| Registration row fields | spec 134-147; `internal/loop/registration.go` | reference | Last seen is whatever the binding documents it observes; the row format is ours. |
| Retired registration fields read and ignored | spec 140 | delete | "Ignore unknown fields" already covers it. |
| Self-registration each session; enforced enrollment | spec 151-152, 259-262; `internal/cli/boot.go`, `internal/op/register.go` | reference | On the page the operator gives the address. |
| One active consuming owner per address; held mail can be taken again | spec 73, 155, 198, 590 | core | Coordinator's decision: another worker gets another address; "newest receipt wins" withdrawn; same-session re-checks stay allowed (held mail can be taken again) and no further lock is added. |
| Serve lease, fencing token, boot reference | spec 154-163; `internal/loop/lease.go` | reference | How we enforce one owner and when a replacement may take over; unchanged. |
| Consume path fenced | spec 164; `internal/op/consume_fence.go` | reference | Same. |
| Lane runs under its runner (ancestry check) | spec 165; `internal/cli/ancestry.go` | reference | Defends against one vendor's shared daemon. |
| Three freshness horizons | spec 295-298; `internal/loop/lease.go:35`, `internal/op/gate.go:17`, `internal/loop/config.go:484` | reference | Presence is off the page except last_seen. |
| Four writers of last_seen | spec 302-310 | host | Which hook refreshes what differs per vendor. |
| Lazy sweep of registration rows | spec 312-320; `internal/loop/sweep.go`; `internal/op/channel.go:180-189` | reference | Pool hygiene, unchanged for ordinary rows; skips a marked row on the slice branch. |
| Retirement (today: only the sweep; `clean` refuses a registered address) | `internal/loop/sweep.go:185`; `internal/cli/clean.go:280-290` | core | Becomes an explicit operator step that removes the enrolment and keeps the mail (slice branch); the `clean` guard is not relaxed. |
| Registration publish by self-repair | `internal/op/register.go:186-267`, `281-286`; `internal/cli/self_check.go:157-177` | reference | A defect today against spec 163: the self-repair write checks only for a fresh claim and never verifies the supplied token (`register.go:205`, `281-286`), unlike the heartbeat (`internal/loop/registration.go:219-222`). Reproduced by codex; repaired by a token check inside the existing lock, as its own commit on the slice branch. |
| Two-second future tolerance | spec 300; `internal/loop/sweep.go:249-292` | reference | Detail of the sweep. |
| Reply ledger (`.owed`) and expiry warning | spec 243-250; `internal/loop/owed.go`; `internal/op/send.go:148-157` | reference | A client convenience; the asker decides how long to wait. |
| Finish gate, doctor, status | `internal/op/gate.go`, `internal/cli/doctor.go`, `internal/op/status.go` | reference | Operator tools. |
| `clean` | `internal/cli/clean.go`, `internal/op/cleanowed.go` | reference | Housekeeping. |
| Hub wire: framing, handshake, codes, deadlines, key pinning | spec 350-567; `internal/hubwire/`, `internal/hubclient/`, `internal/cli/hub*.go` | reference | One binding, not a public contract. |
| Unknown hub send: fail closed, never replay | spec 416-423 | reference | Stricter than the page's "confirm before resending"; meets it. |
| Protocol version field `v: 3` | spec 241; `internal/loop/registration.go:29` | reference | Version of the file binding. |
| Bridges between pools | spec 269-270 | reference | Our program's concern. |
| Inbox-only authority to mutate | spec 256-267 | host | Agent behavior, carried by each wrapper's instruction file. |
| Conformance kit (in-process bindings, vectors) | `conformance/` | reference | Cannot test a foreign participant; a black-box check is still to build. |
| Runner: PTY supervisor, cue, pending-period rules | spec 272-287; `internal/cli/serve.go`, `internal/runner/pty/pty.go` | host | Wake. |
| Manual or automatic attention | `docs/releases/v1.7.4.md:14-22`; `internal/cli/dispatch.go`, `internal/cli/serve.go` | host | A launch choice of our runner. |
| Guard latch and deny list | spec 586-590; `internal/loop/guard.go`, `internal/cli/guard.go`, `internal/cli/guard_hub.go` | host | Mail-pipeline integrity on guarded hosts. |
| End-of-turn commit trigger | spec 215; `internal/cli/turn_end.go` | host | When to commit is the host's choice; the ability to re-take held mail is core (above). |
| Hook templates and merging | spec 592-603, 609-616; `examples/hooks/`, `internal/cli/hooks.go`, `internal/cli/hookmerge.go` | host | Per vendor. |
| Muse identity sidecar | spec 289; `internal/cli/serve_identity.go` | host | One vendor strips the env. |
| Codex daemon and memories handling | spec 165, 598; `internal/cli/codex_daemon.go`, `internal/cli/codex_memories.go` | host | One vendor's process model. |
| Setup, init, shims, `ac`, wrappers, update | `internal/cli/setup.go`, `init.go`, `shims.go`, `dispatch.go`, `lane_launch.go`, `update.go` | host | Installation. |
| Body frame with random delimiter, control bytes stripped | spec 196, 584; `internal/op/display.go:14-17`, `30-62`; `internal/cli/check.go:290-316`, `336-354` | host | How a client shows a body to a model; the page keeps "untrusted". |
| Section 10, removed watchdog | spec 324-326 | delete | Pointer to removed machinery. |

## What the away-address slice does not add

No separate address record (one mark on the existing registration row), no observation saved at sweep time, no queue view, no watchdog, no delivery promise (accepted means accepted into a mailbox that may be unattended), no reserved names and no history record.

## Protections kept unchanged

The program keeps every one of these exactly as at `2d6eae5`; moving their text off the page changes no behavior. No-overwrite link and bounded retry; the per-sender floor; one active owner through the serve lease, fence and consume fence; manual and hookless `ack` as it is; the guard latch and its deny list; the receive-completion check on guarded commits; framed, sanitized display; quarantine; the sweep's lock and re-check; SSH key pinning per address; never replaying an unknown hub send; and the stale-recipient refusal for every ordinary address (`exec/opus-slice-challenge.md`, decided as AC243-Q-SLICE-01).
