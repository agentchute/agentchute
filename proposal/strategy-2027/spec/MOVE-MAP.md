# Move map: today's AGENTCHUTE.md to the short spec and the reference

By opus-xhigh, 2026-12-09. It was revised the same day after codex's review (`proposal/strategy-2027/exec/codex-spec-review.md`, 42 rows). Nothing here changes the program; the code changes the swap needs are listed at the end.

**Sources:**
- The long spec is `AGENTCHUTE.md` at `2d6eae5` (667 lines). "Line N" means line N of that file.
- The lines the spec commit `b962fd3` rewrote are taken *by content* from `AGENTCHUTE.md` at the removal head `05e6f3e` (draft pull request 249). These are lines 182-184, 223, 246-247, 337, 339, 619-621, 637-640 and 645 at base.
- The short spec is `spec/AGENTCHUTE.md` beside this file. "S§n" means its section n.

## How to use this map

Build the reference as one file, `docs/REFERENCE.md`. The short spec links to it by full address, `https://github.com/agentchute/agentchute/blob/main/docs/REFERENCE.md`, because a relative path does not resolve inside someone else's project. If the file name changes, change that one link. Use the twelve parts below, in this order. Each row of the tables says which part a passage goes to.

- **unchanged**: copy the lines verbatim. Apply only the edits named in the row.
- **shortened**: keep the rules the row names, and drop the rest.
- **stays**: the short spec already carries the behaviour. Copy the original text to the reference as well, so that no rule is lost.
- **deleted**: copy nothing.

**Section numbers (coordinator ruling, taken from codex).**
- Every part heading keeps today's section number, for example `## R2. Registration and ownership (was §5)`, and subsections keep their old numbers (`### §5.4 ...`).
- Each program message must name the reference and its topic, not a bare number. Example: "see the AgentChute reference, §5.3 Enforced enrollment". A bare "§5.3" read inside a project would point at the wrong section of the short page.

**Before copying, apply the two decided removals everywhere:**
- Native Windows is not supported. Delete native-Windows cells and clauses. Keep the separate guidance "On a Windows machine, run the Linux build under WSL" in R11, as the README at `05e6f3e` does.
- The old sequence-number name form (`from-<from>_seq-<020d>`, `to-<to>_from-<from>_seq-<020d>`) is no longer read. Delete it, along with phrases such as "either grammar" and "dual-read". The program does both removals on draft pull request 249.

Reference parts:
- R1. Pool layout and discovery (was §3, §4, §14)
- R2. Registration and ownership (was §2 Concurrency, §5, §7.3)
- R3. Message names, ordering and headers (was §6.1, §6.4, §6.5)
- R4. Send, take and file in detail (was §6.2, §6.3, §6.6, §11)
- R5. Runner and wake (was §8)
- R6. Presence, staleness and the sweep (was §9)
- R7. The SSH hub binding (was §13)
- R8. Security detail (was §7.2, §15)
- R9. Hook templates and installation (was Appendix B)
- R10. By-hand procedure (was Appendix C)
- R11. Tested targets (was §2)
- R12. Versions, tests and history (was the opening note, the executable-spec note and Appendix D)

## Section by section

| Lines | Today's section | Goes to | Reason |
| --- | --- | --- | --- |
| 1-2 | Title and `<!-- agentchute-spec v1 -->` marker | The title stays verbatim as the short spec's first line. The marker becomes `<!-- agentchute-spec v2 -->`. | `setup` recognises the file by the `# AGENTCHUTE.md` line and replaces older markers as "drift". It keeps a newer marker (`internal/cli/init.go:32`, `47`, `341-405`). With v2, an older program running `setup` cannot rewrite the short page back to the long v1 page. `specVersion` moves to 2 in the same commit (see "Code changes"). The wire and registration versions do not change. |
| 4 | Opening note: Protocol v2 final, the v2.5 name break, `v: 3` | R12, shortened to three sentences | Keep these facts: the program writes `v: 3` on registrations and shows it as v2.5; the document marker is a separate number; rules change only through `CONTRIBUTING.md`. |
| 6-13 | Executable-spec note (vector names) | R12, unchanged; the short spec keeps one sentence ("the tests win") | Maintainer detail. |
| 17-21 | §1 Purpose | stays (S intro, S§4.1); copy to R5 | Kept: pull only, a sender never wakes anyone, the runner wakes its own agent. The sentence about the deleted push machinery is deleted. |
| 23-33 | §1 Protocol primitives | stays (S§3, S§4.3, S§4.4, S§5); copy to R3, unchanged | The identity details (stamp, suffix, floor) live in R3. |
| 35-42 | §1 Reference implementation | R1, unchanged | Keep the pointers to `EXTENSIONS.md` and the `log` binding. |
| 46-52 | §2 In scope | stays (S§1) | The "substrate-defined pool locator" line moves to R1. |
| 54-55 | §2 Out of scope | stays as S§10 "Not promised", rewritten | "Capability-based routing" becomes "no automatic choice of agent or model". |
| 57-63 | §2 Tested targets | R11, unchanged | |
| 65-70 | §2 Tested-targets table | R11. Delete the native-Windows cells; keep "Linux under WSL" as its own row. | Codex: keep WSL apart from the Windows removal. |
| 72-73 | §2 Concurrency and Access | stays (S§4.3); copy to R2, unchanged | |
| 75-98 | §3 Layout | R1, unchanged, plus `receive-completion.json` (see D6) | |
| 100-105 | §3 Preservation on wipe | R1, unchanged | |
| 107-128 | §4 Discovery | R1, unchanged; the short spec keeps one line (S§1) | |
| 130-142 | §5 opening, §5.1 fields, retired fields | R2; shorten line 140 to "Older rows may carry retired fields; readers ignore them (§6.5)." | |
| 144-149 | §5.2 File mechanics | R2, unchanged; change "Appendix C" to "R10" | |
| 151-152 | §5.3 Enforced enrollment | stays (S§3, S§5); copy to R2, unchanged | Program messages cite §5.3. |
| 154-167 | §5.4 Lease, fencing token, consume fence, ancestry check | stays (S§4.3); copy to R2, unchanged | See D3 for line 163. |
| 171-180 | §6.1 Identity and ordering | stays (S§3); copy to R3, unchanged | |
| 182-184 | §6.1 migration note and unrecognised names | R3, **from `05e6f3e` by content**: the collision retry under a fresh suffix, and "An unrecognized filename in the inbox or its held mail is reported and quarantined by `check` (§11.1)." | `b962fd3`. |
| 186-190 | §6.2 Sender flow | stays (S§3 Send); copy to R4, unchanged | |
| 192-198 | §6.3 steps 1-2, taking again | stays (S§3 Take, S§4.5); copy to R4, unchanged | |
| 200-203 | §6.3 steps 3-4; proof of printing in full | stays (S§3 File, S§4.2); copy to R4, unchanged | |
| 205-211 | Retention and the clean-up one-liner | R4, unchanged | |
| 213 | Backpressure | R4, replaced by the D2 text | |
| 215 | `turn-end` order; benign duplicate on take | stays (S§4.2); copy to R4, unchanged | |
| 217-221 | §6.4 Envelope | stays (S§3 Message); copy to R3, unchanged | |
| 223 | Compatibility fields | R3, from `05e6f3e` by content | `b962fd3` removed the old reference form. |
| 225-238 | Header grammar | R3, unchanged | |
| 240-241 | §6.5 Forward compatibility and size | stays (S§3); copy to R3, unchanged | |
| 243-249 | §6.6 Reply obligations | stays (S§5); copy to R4 **from `05e6f3e`** (key `(to, from, timestamp, random-suffix)`). Add one sentence: "An entry in the retired sequence-only form is kept and reported by `pending`, `check` and the finish check until `clean --owed --yes` removes it; a reply never matches it and it never counts as overdue." | D5; the sentence describes `05e6f3e` (`internal/loop/owed.go:124-129`, `internal/op/cleanowed.go:57-71`). |
| 253-254 | §7.1 Direct addressing | stays (S§3) | |
| 256-267 | §7.2 Authority to change project state | stays (S§8); copy to R8, unchanged | The tiered destructive-authorization decision stays a project-policy pointer (`docs/decisions/delegated-destructive-authorization.md`), not a program guarantee. |
| 269-270 | §7.3 Identity and bridges | R2, unchanged | |
| 272-279 | §8 Wake and the cue line | stays (S§4.1); copy to R5, unchanged | |
| 281 | Wake cue is best effort | stays (S§4.1); copy to R5; delete only the native-Windows clause | |
| 283-287 | Pending-wake rules; remote runners | stays (S§4.1); copy to R5, unchanged | |
| 289 | Muse identity file | R5, unchanged | |
| 291-300 | §9 Presence, three time limits, clock skew | stays (S§4.4); copy to R6, unchanged | |
| 302-310 | Four writers of `last_seen` | R6, unchanged | |
| 312-320 | Lazy sweep and its triggers | stays (S§4.4); copy to R6, unchanged | |
| 322 | "No watchdog" paragraph | R6, corrected per D1 | |
| 324-326 | §10 Watchdog (removed) | deleted | No program message cites §10. |
| 328-339 | §11 Quarantine | stays (S§4.5); copy to R4, with lines 337 and 339 **from `05e6f3e`** | R4 must name unread *and held* retired files, and keep the operator recovery text. Program messages cite §11. |
| 341-348 | §12 Non-goals | S§10, rewritten. Copy to R7 and R12 unchanged: "no dynamic capability negotiation beyond the version handshake and the static registration field" and "sync or replication of pool state stays excluded from the reference program". | Codex "lost in the move": the short page now carries "no permanent delivery record" and "no capability negotiation beyond the version handshake". |
| 350-352 | §13 Opening | R7, unchanged | `docs/hub.md` stays the operator guide. |
| 354-358 | §13.1 Name and carriage | R7; version per D4 | |
| 360-368 | §13.2 Framing | R7, unchanged | |
| 370-384 | §13.3 Handshake | R7; version per D4 | |
| 386-414 | §13.4 Vocabulary, `send`, notes | R7, unchanged | |
| 416-423 | §13.5 Ambiguous send | stays (S§3, S§9); copy to R7, unchanged | |
| 424-437 | §13.6 Disconnect after a claim; §13.7 Remote `turn-end` | R7, unchanged | |
| 439-460 | §13.8 Timeouts, authorization lifetime, one-shot masters | R7, unchanged | |
| 462-504 | §13.9 Identity pinning; §13.9a | R7, unchanged | |
| 506-566 | §13.10 Error codes | R7, unchanged | |
| 568-569 | §14 Namespace | R1, shortened to "State lives under the fixed `.agentchute/loop` directory." | |
| 573-590 | §15 trust, pinning, injection, guard, hub-command rule, re-check | stays (S§8, S§4.2, S§3); copy to R8, unchanged | |
| 592-601 | Guard coverage per host | stays as the S§7 table; copy to R8, unchanged | |
| 603 | Recovery from mixed hook trust | stays (S§7); copy to R8, unchanged | |
| 605 | Shared GitHub credential | R8, unchanged | |
| 609-615 | Appendix B: hook templates, installation, stop loops | R9, unchanged, plus the per-host retried-stop rule (row 35 below) | |
| 617-649 | Appendix C: by-hand walkthrough | R10, **from `05e6f3e` by content** (D7), with one fix: the commit step's target is `archive/<consumed-ts>_to-<id>_<file>` from the loop root, not `../archive/` | Codex: the inherited `../archive/` points outside the loop (line 648; `ArchiveMessageDest` in `internal/loop/inbox.go`). |
| 651-667 | Appendix D: compatibility history | R12 keeps one line linking to the history by full address: `https://github.com/agentchute/agentchute/blob/main/CHANGELOG.md` and `.../tree/main/docs/releases` | The short page promises history in the reference; this keeps that promise without copying it. |

New on the short spec, with no source line above:
- S§2 "Coordinator": Alex's goal of 2026-12-09.
- S§5: gathered from §6.6, §9 and `internal/op/gate.go`.
- S§6: `DIRECT-CALLS.md` and `MODEL-CHOICE.md`. The swap gives them final paths on `main` and full links on the page.
- S§7: lines 592-601 and the enrollment text in `CLAUDE.md`.
- S§9: the program's own help.

## Codex's 42 rows: what the page does, and what the reference gets

Ways (coordinator's three):
- **1**: rewritten on the page so it is true.
- **2**: reworded so it does not overclaim; the edge goes to the reference.
- **3**: left as it is; the precise form goes to the reference.

Count after the second round (coordinator, 2026-12-09): way 1, 13 rows; way 2, 29 rows; way 3, none. Rows 8, 18 and 32 moved from way 3 to way 2 in that round.

| # | Way | Page now | Reference gets (part) |
| ---: | :---: | --- | --- |
| 1 | 2 | intro: "by default each agent's runner wakes it" | The runner attempts a cue in automatic attention only; manual lanes get none; delivery proves neither work nor reply (R5). |
| 2 | 1 | intro and S§4.2 say "guarded session" (defined in S§2), not "hosts with an end-of-turn hook"; S§4.2 renamed "Filing at turn end"; `ack` "files all held mail, shown in full or not", including on a hook-capable host whose hook is not trusted | Outside a guarded session `ack` archives unconditionally; inside one, its armed latch refuses a direct `ack` (`internal/cli/ack.go:167`, `internal/cli/serve.go:229-254`) (R4 §6.3 step 4). |
| 3 | 1 | intro: "who is registered, how much mail waits for each, and which of its own asks are still unanswered" | none |
| 4 | 1 | full repository link; for an older program, its release tag, and for releases before this page the long `AGENTCHUTE.md` | QUESTIONS.md question 2 (v1.7.4 and earlier have no `docs/REFERENCE.md`). |
| 5 | 2 | "A lane's mail commands and hooks act on its own pool." | `setup` also manages per-user state; explicit locators and hub administration reach wider (R1). |
| 6 | 2 | "Mail is sent, taken and filed the same way through a hub." | `clean --mailbox` is hub-local; runner attention and receive completion keep client-local state; remote gate replies carry no blocking fingerprint, so the retried-stop release never happens through a hub (`internal/op/gate.go:64`) (R7). |
| 7 | 2 | "Each lane gets one at launch." | An explicit address is optional; the launcher takes an existing environment identity or the wrapper's own name (R2). |
| 8 | 2 | "a body, which writers must send as UTF-8" | Readers cap bytes but do not validate the encoding (`internal/cli/send.go:727-735`); display works on runes (R3). |
| 9 | 2 | the "says when it was last seen" clause dropped (S§3, S§4.4) | The direct stale check reports last-seen time and age; a recipient that goes stale between the check and the locked delivery gets the racing-recipient message (R4). |
| 10 | 2 | "If a send reports an unknown outcome, the message may have arrived." | An unknown outcome is a hub send that may have gone out without a final answer; a connection failure before sending is a plain failure (R7 §13.5). |
| 11 | 1 | "a body given with `--body-file` is still in your file. The program tries to save a body read from standard input." | Preflight can return before stdin is read; a capped read or the save itself can fail (R4 §6.2). |
| 12 | 2 | "Confirm that it did not before sending again" | `status` shows totals and cannot prove that one message was not delivered; confirm that message with the recipient or in its mailbox on the pool (R7 §13.5). |
| 13 | 2 | "in time order; parallel sends from one sender can land out of that order" | The order is by timestamp among the messages present at one take. Minting and publishing use separate locks, so parallel sends can be published in another order (`internal/loop/inbox.go:147`, `internal/loop/seq.go:179-193`). Held mail replays first (R3 §6.1). |
| 14 | 2 | "marked as taken before" | The mark means claimed earlier and not filed, not proof of display (R4). |
| 15 | 2 | "New mail in one take stops at a small size…; the rest waits" | The 12 KiB budget covers new rendered messages. All held mail replays. The remaining-count line appears only when a budget or count limit stopped the take (R4 §6.3). |
| 16 | 2 | "In automatic attention (the default), new mail wakes its recipient." | A missing or inactive runner and manual attention give no wake (R5). |
| 17 | 2 | "By default a busy agent gets the line…" | `after-idle` is the default; `after-grace` and `always` can interrupt a busy agent with the first cue; repeats wait for idle (R5). |
| 18 | 2 | the ordered step now applies to "a guarded session" | Exact order: registration repair; archive checked for ownership and completion; clear the session's latch; finish check. A withheld archive still yields a gate result, and unguarded runs archive on a different condition (R4 §6.3). |
| 19 | 2 | "While a guarded session holds taken mail"; the list says "such as" and "The full list is in the reference" | It is the latch of the matching guarded session, and a peek (`check --no-archive`) arms it. The full list adds the guarded hub commands (authorize, join, session), limits on the form of a direct send, and the command-input size limit (R8 §15). |
| 20 | 2 | "refused while the first still renews its claim" | Also refused for a stale same-machine claim whose recorded process is alive on the same boot. A shared mount has no cross-machine process proof. Through a hub, the owner checked is the hub session process (R2 §5.4). |
| 21 | 1 | "After a clean stop, a replacement can start at once. After a crash, it waits until the old claim has gone 10 seconds without renewal…" | A clean release removes the claim (`internal/loop/lease.go:383-399`) (R2 §5.4). |
| 22 | 2 | "A replaced runner's sends are refused. With a client that supports fencing, the program also refuses its takes and filings while the new owner's claim is readable and fresh." | Take and file fencing needs a readable, fresh claim and a fence-aware client; a request with no token field from an older hub client is not fenced (`internal/op/consume_fence.go:20-44`). The D3 fix does not change this (R2 §5.4). |
| 23 | 2 | "A command that inherited a lane's runner environment…" | The ancestry check needs runner metadata; a bare `--as` in a hand-run session is supported (R2 §5.4). |
| 24 | 2 | "By default, Codex lanes start with…" | Both flags are capability-probed; some launch modes cannot take them; explicit memory options win (R5, R9). |
| 25 | 2 | "lists every readable registration… and, where it can tell, whether its runner is alive" | An abandoned inbox with no row is not listed. Liveness is an observation, and missing or remote runner state shows "attention unavailable here" (`internal/op/status.go:68-82`) (R6). |
| 26 | 2 | "removes another participant's registration that is older than the limit and whose claim is gone or stale. It keeps one whose claim it cannot read." | The test is checked again under the lock. It does not prove that a process died (`internal/loop/sweep.go:105-117`, `215-220`) (R6). |
| 27 | 1 | "`clean --mailbox <address>` shows a plan…; adding `--yes` deletes it, unread and held mail included. It runs only on the machine that holds the pool" | `internal/cli/clean.go:90-92` refuses a remote pool (R4, replacing line 213). |
| 28 | 1 | "it refuses while the address has a registration or a runner claim that is still fresh" | An unreadable guard file also blocks. A stale claim with no row gets no live-process check (R4). |
| 29 | 2 | "Until a dead participant's registration goes stale (1 hour after its last refresh, by default)" | The window runs from the last registration time with the pool's limit; death is not observed; a swept address is unknown (R6). |
| 30 | 2 | "The next claiming take tries to move a waiting message aside… If the move fails, the file stays where it is. The take normally goes on with the rest." | A failed quarantine of an unreadable message, a listing error or a fence error ends the take; `check --no-archive` reports without moving anything (`internal/op/claim.go:177-188`, `216-225`) (R4 §11). |
| 31 | 2 | "blocks while files with bad names wait unmoved. The next claiming take tries again." | The gate counts unread canonical names and files with bad names, held ones included; it does not read held bodies. A held, well-named, unreadable body stops `check` while the gate only warns about held mail (R4 §11). |
| 32 | 2 | "After delivering an ask, the program records it… A bookkeeping warning means the ask was delivered but is not tracked." | Delivery and recording are separate commits (`internal/op/send.go:143-156`) (R4 §6.6). |
| 33 | 2 | "`pending` lists the asker's open asks, `check` reports overdue ones, and the finish check warns about both." | `status` is only the roster; `check` also reports retired entries (R4 §6.6). |
| 34 | 1 | "Overdue entries stay until a reply clears them or `clean --owed --yes` prunes them; without `--yes` it only shows the plan." | A matching late reply discharges an overdue entry (`internal/op/claim.go:410`) (R4 §6.6). |
| 35 | 1 | the heading is now "The finish check"; "Some hosts let a retried stop through when nothing changed, so that a lane does not loop; the rule for each host, and through a hub, is in the reference." | Per host (`internal/cli/turn_end.go:218-257`): Claude Code (JSON) and Codex need the same session, turn and blocking fingerprint and an active retry, then show "finish gate still blocked". Gemini releases silently. Muse lets any active retry through. Antigravity keeps blocking. A remote gate has no fingerprint (`internal/op/gate.go:64`), so the release never happens through a hub (R9). |
| 36 | 2 | "While its files exist, the pool shows whether a message waits, is held or was filed; it keeps no permanent record." Also S§10. | Archives are caller-managed; there is no per-message receipt or history (R4 retention). |
| 37 | 1 | the verdict's own words: "a split, with no winner under the agreed rule" | none (`proposal/strategy-2027/stage1/RESULT.md:7-9`) |
| 38 | 1 | "has no mailbox and no terminal of its own. It writes its output to files, and the coordinator can follow up only by resuming its session." | none (`DIRECT-CALLS.md`) |
| 39 | 2 | "If the end-of-turn hook of a guarded lane stops running, the lane keeps holding its mail"; the Codex row says "otherwise `ack`" | A Codex launch that finds missing hook trust starts unguarded and tells the agent to `ack` (`internal/cli/serve.go:238-252`) (R8 guard recovery). |
| 40 | 1 | "It never stops pushes or releases, and it blocks only a few deletions." | none |
| 41 | 2 | "Register: done by the runner at launch; by hand `agentchute boot …`" | Grok has no lifecycle hooks; a hand-run session without a runner uses its own address (R9). |
| 42 | 1 | "Prune: … shows the plan; add `--yes` to apply. `--mailbox` runs only on the pool's machine." | `--owed` needs the asker's address (R4). |

## Where the long text and the code disagree (codex's rulings, taken)

| # | Spec text | Ruling and reference text |
| --- | --- | --- |
| D1 | Line 322: "A sender doesn't care whether the recipient is live". | Correct the text. A send refuses an unknown, unreadable or stale row; it never probes the recipient's process; in a race only the error wording changes (`internal/op/send.go:60`, `163`; `internal/loop/seq.go:107`). |
| D2 | Line 213: a dead inbox "grows without bound"; remove the directory by hand. | Correct and narrow. A runner can be gone while its row is still fresh, so mail can still pile up. The limit bounds only the *period* of acceptance after the last refresh; there is no byte or count quota, and the existing backlog stays. Clean-up is `clean --mailbox <id>`: hub-local, plan then `--yes`, refused while a registration or fresh claim exists (`internal/loop/seq.go:114`; `internal/cli/clean.go:90`, `182`, `285`). |
| D3 | Line 163: every registration write from `serve` verifies the fencing token. | Keep the text as the rule, and fix the code before calling it universal. The heartbeat checks the token under the lock (`internal/loop/registration.go:212-222`). Registration self-repair checks only a *fresh* competing owner, and skips the comparison when the claim is stale or unreadable (`internal/op/register.go:205`, `281-286`). Neither removal commit changes this. See "Code changes". |
| D4 | Lines 356 and 381: hub protocol "version 1", "v1 is the only version at ship". | Correct the text. Wire version 2 is current and 1 is the minimum (`internal/hubwire/frame.go:15-16`); negotiation checks compatible ranges, and accepting v1 does not give v1 clients all v2 behaviour (`internal/hubwire/handshake.go:20`). Registration `v: 3` and the document marker are separate numbers. |
| D5 | Lines 246-247: the ledger records `(to, from, seq)`. | Correct, using `05e6f3e`. The only key is recipient, sender, timestamp and suffix. Codex's ruling said a sequence-only ledger "is reported invalid and stays intact"; that held at `ece4c27` but not at `05e6f3e`, where retired entries load beside valid ones (see the 243-249 row). |
| D6 | Lines 75-96: the `state/<agent-id>/` listing. | Add `receive-completion.json`, including its client-side copy for a remote lane. It records the session, count and digest of the exact sorted file names after a take finished printing. It proves neither that the host showed them nor that the task ran (`internal/loop/receive_completion.go:40-77`). |
| D7 | Lines 617-649: by-hand procedure with `seq` names. | Use `05e6f3e`'s Appendix C (`b962fd3`): the per-sender floor, current names, the original-delivery reference, and bounded fresh-suffix retries. Apply the `archive/` fix from the 617-649 row. |
| D8 | Program messages citing text the spec does not have. | Code change, not text. See "Code changes". |

## Code changes the swap needs

Line numbers are at `05e6f3e`.

1. **D3, fencing on registration self-repair.**
   - Self-repair must verify the runner's fencing token under the agent lock even when the claim is stale or unreadable, as the heartbeat does (`internal/op/register.go:205`, `281-286`; compare `internal/loop/registration.go:212-222`).
   - A fix exists on `slice/away-address` at `3f979ed04303`; port that part alone.
2. **D8, two wrong citations.**
   - `internal/cli/hub_errors.go:37` cites a nonexistent "§6.7". Point it to the R7 topic on channel loss and relaunch.
   - `internal/cli/send.go:210` cites "§6.4" for "your reply MUST NOT propagate --ask". No such rule exists; the code warns on a self-ask and accepts both flags. Word it as advice.
3. **Document marker v2.**
   - Set `<!-- agentchute-spec v2 -->` on the page and `specVersion = 2` (`internal/cli/init.go:42`).
   - Update `internal/cli/init_test.go:408`, `430`, `454`, `477` and `internal/cli/doctor_test.go:124`, `145`, `169` together.
4. **Program messages name the reference and its topic.**
   - §5.3: `internal/cli/doctor.go:1357`, `internal/cli/hub_errors.go:124`, `128`, `internal/cli/pending.go:236`, `internal/op/gate.go:242`.
   - §6.1, §6.4, §11: `internal/op/claim.go:83`, `191`, `196`, `287`, `309`, `internal/op/gate.go:235`.
   - §15: `internal/cli/guard.go:61`, `562`, `internal/cli/send.go:53`.
   - Update the assertions that match these strings in the same change.
5. **Instruction text that `setup` writes.**
   - Change "AGENTCHUTE.md Appendix C" to the R10 link in `templates/enrollment/agents.md:82` and `templates/enrollment/wrapper.md:59`.
   - In this repository, change `AGENTS.md:88`, `97`, `167` and `CLAUDE.md:61` (Appendix C to R10, §2 to R11, §12 to S§10).
   - Template marker constants and the generated copies move together (`internal/cli/init.go:489`).
6. **No change, but run:**
   - `internal/cli/hooks.go:437` only checks that the root `AGENTCHUTE.md` exists; keep that location. `main.go:31` embeds it as before.
   - `internal/spectest` reads the JSON vectors, not the prose; run it unchanged.
   - Add `docs/REFERENCE.md` to `tools/fact-sweep.sh:12` if counts move there.
- About 119 `§` mentions in Go comments are not user-facing; fix them when touched.
