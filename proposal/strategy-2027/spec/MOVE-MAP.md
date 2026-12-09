# Move map: today's AGENTCHUTE.md to the short spec and the reference

By opus-xhigh, 2026-12-09. Source: `AGENTCHUTE.md` at `2d6eae5` (667 lines). "Line N" means line N of that file. The short spec is `spec/AGENTCHUTE.md` beside this file; "S§n" means its section n. Nothing here changes the program.

## How to use this map

Build the reference as one file, `docs/REFERENCE.md`. That name is my proposal and the coordinator may change it; if so, change the one pointer in the short spec's opening paragraph to match. Use the twelve parts below, in this order. Each row of the table says which part a passage goes to.

- **unchanged**: copy the lines verbatim. Apply only the edits named in the row.
- **shortened**: keep the rules the row names, and drop the rest.
- **stays**: the short spec already carries the behaviour. Copy the original text to the reference as well, so that no rule is lost.
- **deleted**: copy nothing.

Every part heading keeps today's section number in brackets, for example `## R2. Registration and ownership (was §5)`, and subsections keep their old numbers (`### §5.4 ...`). The program's messages cite those numbers (see "Pointers that break" below), and this keeps them findable.

Before copying, apply the two decided removals everywhere:
- Windows is not supported. Delete Windows and WSL mentions.
- The old sequence-number name form (`from-<from>_seq-<020d>`, `to-<to>_from-<from>_seq-<020d>`) is no longer read. Delete it, along with phrases such as "either grammar" and "dual-read".

Both removals are being made in the code on branch `chore/drop-windows-old-names`. Until that branch merges, the program still reads old names.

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
- R12. Versions and tests (was the opening note and the executable-spec note)

## Section by section

| Lines | Today's section | Goes to | Reason |
| --- | --- | --- | --- |
| 1-2 | Title and `<!-- agentchute-spec v1 -->` marker | stays, verbatim, as the first two lines of the short spec | `setup` recognises the file by the `# AGENTCHUTE.md` line and decides whether to replace it by the marker version (`internal/cli/init.go:32`, `47`, `341-405`). The same marker with new content replaces older copies as "drift". A marker bump needs `specVersion` changed in the same commit. |
| 4 | Opening note: Protocol v2 final, the v2.5 name break, `v: 3` | R12, shortened to three sentences | This is history. Keep these facts: the program writes `v: 3` on registrations and shows it as v2.5; rules change only through `CONTRIBUTING.md`; history is in `CHANGELOG.md`. |
| 6-13 | Executable-spec note (vector names) | R12, unchanged; the short spec keeps one sentence ("the tests win") | The vector list is maintainer detail. |
| 17-21 | §1 Purpose | stays (S intro, S§4.1); copy to R5 | Kept: pull only, a sender never wakes anyone, the runner wakes its own agent. The wake is now a stated requirement, not an aside. The history sentence about the deleted push machinery is deleted. |
| 23-33 | §1 Protocol primitives | stays (S§3, S§4.3, S§4.4, S§5); copy to R3, unchanged | Each primitive becomes a behaviour on the page. The identity details (stamp, suffix, floor) live in R3. |
| 35-42 | §1 Reference implementation | R1, unchanged | These are the file-store choices. Keep the pointers to `EXTENSIONS.md` and the `log` binding. |
| 46-52 | §2 In scope | stays (S§1) | The old "substrate-defined pool locator" line moves to R1. |
| 54-55 | §2 Out of scope | stays as S§10 "Not promised", rewritten | "Capability-based routing" now reads "no automatic choice of agent or model". The coordinator chooses (Alex's goal, S§6). |
| 57-63 | §2 Tested targets: single host, hub, network mount | R11, unchanged | Fail-closed compatibility detail. |
| 65-70 | §2 Tested-targets table | R11, unchanged except that the Windows cells are deleted | Windows is not supported (decided). |
| 72-73 | §2 Concurrency and Access | stays (S§4.3); copy to R2, unchanged | |
| 75-98 | §3 Layout | R1, unchanged; add one line `receive-completion.json  # proof that a take printed in full (§6.3)` under `state/<agent-id>/` | **Disagreement D6.** |
| 100-105 | §3 Preservation on wipe | R1, unchanged | |
| 107-128 | §4 Discovery | R1, unchanged; the short spec keeps one line (S§1) | Pool discovery is file layout, not behaviour. |
| 130-142 | §5 opening, §5.1 fields, retired fields | R2; the retired-fields paragraph (line 140) is shortened to "Older rows may carry retired fields; readers ignore them (§6.5)." | The generic parser already ignores unknown keys. |
| 144-149 | §5.2 File mechanics | R2, unchanged; change "Appendix C" to "R10" | |
| 151-152 | §5.3 Enforced enrollment | stays (S§3 "sender is not registered", S§5 finish check); copy to R2, unchanged | Program messages cite "§5.3" (see "Pointers that break"). |
| 154-167 | §5.4 Lease, fencing token, consume fence, ancestry check | stays as behaviour (S§4.3); copy to R2, unchanged | **Disagreement D3** (line 163). |
| 171-180 | §6.1 Identity and ordering | stays (S§3: unique, whole, order per sender); copy to R3, unchanged | |
| 182 | §6.1 Migration note (reading both name forms) | deleted | Decided by Alex on 2026-12-09: the old form is no longer read. |
| 184 | Unrecognised names | R3, unchanged; delete "(either grammar)" | |
| 186-190 | §6.2 Sender flow | stays (S§3 Send); copy to R4, unchanged | |
| 192-196 | §6.3 Steps 1-2: take, frame, budget, quarantine on take | stays (S§3 Take, S§4.5); copy to R4, unchanged | |
| 198 | Taking again during a turn | stays (S§3 Take); copy to R4, unchanged | |
| 200-201 | Steps 3-4: act, `ack` | stays (S§3 File, S§4.2); copy to R4, unchanged | |
| 203 | Proof that a take printed in full | stays (S§4.2, with its limit); copy to R4, unchanged | |
| 205-211 | Retention and the clean-up one-liner | R4, unchanged | Housekeeping. |
| 213 | Backpressure | R4, shortened and corrected to: "A recipient's inbox grows only until its registration is older than `stale_after`; after that, sends are refused. Delete an abandoned mailbox with `clean --mailbox <id>`; it refuses a registered or live address." | **Disagreement D2.** |
| 215 | `turn-end` order; benign duplicate on take | stays (S§4.2); copy to R4, unchanged | |
| 217-221 | §6.4 Envelope | stays (S§3 Message); copy to R3, unchanged | |
| 223 | Compatibility fields | R3, shortened: delete its last sentence (the old reference form) | Old form decided. |
| 225-238 | Header (frontmatter) grammar | R3, unchanged | Only a file writer needs it. |
| 240-241 | §6.5 Forward compatibility and size | stays (S§3: unknown fields ignored, 4 MiB); copy to R3, unchanged | |
| 243-249 | §6.6 Reply obligations | stays (S§5 "Who owes a reply"); copy to R4, unchanged except that `seq` (lines 246, 247) becomes "message reference" | **Disagreement D5.** |
| 253-254 | §7.1 Direct addressing | stays (S§3) | |
| 256-267 | §7.2 Authority to change project state | stays (S§8, two sentences); copy to R8, unchanged | Needed by an unattended team: what allows an agent to act. |
| 269-270 | §7.3 Identity and bridges | R2, unchanged | Our program's concern. |
| 272-279 | §8 Wake: hosts with and without their own loop; the cue line | stays (S§4.1); copy to R5, unchanged | **Moved back on the page** (Alex's goal). |
| 281 | Wake cue is best effort | stays (S§4.1 limits); copy to R5 with the Windows clause deleted | |
| 283-287 | Pending-wake rules; remote runners | stays (S§4.1, in brief); copy to R5, unchanged | |
| 289 | Muse identity file | R5, unchanged | One vendor's process model. |
| 291-300 | §9 Presence, three time limits, clock skew | stays (S§4.4); copy to R6, unchanged | **Moved back on the page.** |
| 302-310 | Four writers of `last_seen` | R6, unchanged | Differs per host. |
| 312-320 | Lazy sweep and its triggers | stays (S§4.4); copy to R6, unchanged | |
| 322 | "No watchdog" paragraph | R6: keep the first sentence; delete "A sender doesn't care whether the recipient is live (the message waits in the inbox regardless)"; keep the rest | **Disagreement D1.** |
| 324-326 | §10 Watchdog (removed) | deleted | A pointer to removed machinery. No program message cites §10. |
| 328-339 | §11 Quarantine | stays (S§4.5); copy to R4, unchanged except "(either grammar, §6.1)" becomes "(§6.1)" | Program messages cite "§11". |
| 341-348 | §12 Non-goals | stays as S§10, rewritten | "No coordinator/router agents" contradicts Alex's goal. It becomes: the coordinator is an ordinary participant with no extra powers (S§2), and the program makes no automatic choice (S§6). "No cross-agent liveness tracking" becomes "nobody is told when a participant stops". The rest is kept. |
| 350-352 | §13 Opening | R7, unchanged | Alex: the hub stays, as one binding. `docs/hub.md` stays the operator guide. |
| 354-358 | §13.1 Name and carriage | R7, unchanged except the version: "version **1** (integer)" becomes "version 2, accepting 1" | **Disagreement D4.** |
| 360-368 | §13.2 Framing | R7, unchanged | |
| 370-384 | §13.3 Handshake | R7, unchanged except that "v1 is the only version at ship" is replaced by "v2 is current; v1 clients are still accepted" | **Disagreement D4.** The hub-upgrades-first rule is also in S§9. |
| 386-414 | §13.4 Vocabulary, `send`, notes | R7, unchanged | |
| 416-423 | §13.5 Ambiguous send | stays (S§3 "No answer means unknown", S§9); copy to R7, unchanged | |
| 424-437 | §13.6 Disconnect after a claim; §13.7 Remote `turn-end` | R7, unchanged | |
| 439-460 | §13.8 Timeouts, SSH authorization lifetime, one-shot masters | R7, unchanged | |
| 462-504 | §13.9 Identity pinning; §13.9a Writers under a migrated hub tree | R7, unchanged | S§8 keeps "one key = one address". |
| 506-566 | §13.10 Error codes | R7, unchanged | |
| 568-569 | §14 Namespace | R1, shortened to "State lives under the fixed `.agentchute/loop` directory." | The old-namespace history is deleted. |
| 573 | §15 Cooperative trust | stays (S§8); copy to R8, unchanged | |
| 575 | Remote lanes add per-key pinning | stays (S§8); copy to R8, unchanged | |
| 577-584 | Indirect prompt injection; bodies are untrusted; wrapper rule | stays (S§8); copy to R8, unchanged | |
| 586 | Guard and its deny list | stays (S§4.2, list in one line); copy to R8, unchanged | **Moved back on the page.** |
| 588 | Hub-command rule of the guard | R8, unchanged | |
| 590 | Same-session re-check | stays (S§3 Take); copy to R8, unchanged | |
| 592-601 | Guard coverage per host | stays as the S§7 table; copy to R8, unchanged | |
| 603 | Recovery from mixed hook trust | stays (S§7, one sentence); copy to R8, unchanged | |
| 605 | Shared GitHub credential | R8, unchanged | Team practice, not protocol. |
| 609-615 | Appendix B: hook templates, installation, stop loops | R9, unchanged | S§5 keeps the stop-loop release in one sentence. |
| 617-649 | Appendix C: by-hand walkthrough | R10, replaced by codex's rewrite to current names (branch `chore/drop-windows-old-names`) | **Disagreement D7.** |
| 651-667 | Appendix D: compatibility history | deleted | `CHANGELOG.md` and `docs/releases/` hold release history. None of it is a rule. |

New on the short spec, with no source line above:
- S§2 "Coordinator": Alex's goal of 2026-12-09.
- S§5 "What the coordinator can rely on": gathered from §6.6, §9 and `internal/op/gate.go`.
- S§6, giving work by strength: `DIRECT-CALLS.md` and `MODEL-CHOICE.md`. Where those two files will live on `main` is the coordinator's call; the short spec names them only.
- S§7, hosts table: lines 592-601 and the enrollment text in `CLAUDE.md`.
- S§9, commands: the program's own help.

## Where the long text and the code disagree

| # | Spec text | Code at `2d6eae5` | Fix in the reference |
| --- | --- | --- | --- |
| D1 | Line 322: "A sender doesn't care whether the recipient is live (the message waits in the inbox regardless)". | A send to a stale recipient is refused (`internal/op/send.go:60-81`, `internal/cli/send.go:459-462`). Line 189 of the same spec says so too. | Delete the sentence. |
| D2 | Line 213: a dead inbox "grows without bound"; the remedy is removing its directory by hand. | Sends stop once the row is stale (D1). `clean --mailbox <id>` exists and refuses a registered or live address (`internal/cli/clean.go:182-303`). | Use the corrected text in the line 213 row. |
| D3 | Line 163: every registration write from `serve` verifies the fencing token. | The heartbeat checks the token under the lock (`internal/loop/registration.go:219-222`). The self-repair write checks only `registrationLiveElsewhere` (`internal/op/register.go:205`, `281-286`), which compares tokens only while the claim is fresh, and skips the comparison when the claim is stale or unreadable. The removal map records codex's reproduction. A fix is on `slice/away-address`, unmerged. | Leave the text; it is the rule. Mark the gap until the fix merges. |
| D4 | Lines 356 and 381: hub protocol "version 1", "v1 is the only version at ship". | `internal/hubwire/frame.go:15-16`: `Version = 2`, `MinVersion = 1`. Line 390 of the same spec describes v2. | Use the corrected text in the §13.1 and §13.3 rows. |
| D5 | Lines 246-247: the open-ask ledger records `(to, from, seq)`. | The ledger keys on the full message identity: recipient, sender, timestamp and suffix for current names (`internal/loop/owed.go:52-68`). | Replace `seq` with "message reference". |
| D6 | Lines 75-96: the `state/<agent-id>/` listing. | It omits `receive-completion.json` (`internal/loop/receive_completion.go:62`). | Add the line given in the §3 row. |
| D7 | Lines 617-649: the by-hand procedure writes `from-<from>_seq-<020d>.md` names. | Today the program reads them (line 182). Once the old-name reading is removed, a file written this way will be quarantined. | Replace Appendix C with codex's current-name rewrite before or with that merge. |
| D8 | Program messages that cite text the spec does not have. | `internal/cli/hub_errors.go:37` cites "§6.7"; the spec has no §6.7. `internal/cli/send.go:211` cites "§6.4" for "your reply MUST NOT propagate --ask"; §6.4 has no such rule. | This is a code fix, not a text fix. List it for codex. |

## Pointers that break when the numbering changes

User-facing text cites today's section numbers. If the reference keeps the old numbers in its headings (as above), each message only needs "AGENTCHUTE.md" changed to the reference name; otherwise each needs a new pointer. Either way this is a code change, so it needs the coordinator's ruling.

- "§5.3": `internal/cli/doctor.go:1357`, `internal/cli/hub_errors.go:124`, `128`, `internal/cli/pending.go:231`, `internal/op/gate.go:236`.
- "§6.1", "§6.4", "§11": `internal/op/claim.go:83`, `181`, `186`, `285`, `307`, `internal/op/gate.go:229`.
- "§15 guard": `internal/cli/guard.go:61`, `562`, `internal/cli/send.go:54`.
- "§6.7" and "§6.4" (wrong today, D8): `internal/cli/hub_errors.go:37`, `internal/cli/send.go:211`.
- "AGENTCHUTE.md Appendix C":
  - in the enrollment templates that `setup` writes into every project: `templates/enrollment/agents.md:82`, `templates/enrollment/wrapper.md:59`;
  - in this repository: `AGENTS.md:88`, `CLAUDE.md:61`.

  Point them at R10.
- "AGENTCHUTE.md §2" and "§12": `AGENTS.md:97`, `167`. These become R11 and the short spec's §10.
- About 119 `§` mentions in Go comments. These are not user-facing; fix them when touched.
