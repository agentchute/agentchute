# Changelog

All releases of the agentchute reference CLI. The protocol spec itself ([`AGENTCHUTE.md`](AGENTCHUTE.md)) tracks its own version; Protocol v2.5 is the deliberate wire break recorded below.

The repo follows a release-squash convention: each release lands on `main` as a single squash commit, then is tagged. Intermediate tags between release squashes (e.g., feature branches) are not part of the main release history. (v0.9.0 was landed as a sequence of dual-gated PRs rather than one squash.)

## v1.8.2 (2026-12-19) — shorter enrollment and safer project defaults

- **Automatic wake.** The runner defers its cue and interrupt at recognized confirmation prompts. Detection is best effort. Manual attention still prevents all automatic typing.
- **Enrollment v40.** Setup now writes shorter instructions in all five files. It preserves text outside the marked blocks (#255).
- **Hook repairs.** The repair commands printed by `doctor` target the project and loop it inspected, even when you run them from another project (#256).
- **Claude permissions.** New projects no longer grant broad access to `git add`, `git commit` or `git worktree`. Existing project rules are preserved (#256).
- **Release verification.** Before publication, two temporary agents exchange mail using the installed release binary. The check covers inbox isolation, unread mail, acknowledgement and replay (#256).

The mail format, SSH wire and registration format are unchanged. See the [upgrade instructions](docs/releases/v1.8.2.md).

## v1.8.1 (2026-12-18) — repository moved to AlexAvilov/agentchute

The installer, updater, website and documentation now point to [AlexAvilov/agentchute](https://github.com/AlexAvilov/agentchute). The Go install path stays `github.com/agentchute/agentchute`.

- **Installer.** The installer now recognizes a release tag after GitHub redirects to a new owner (#252). If you saved an older `install.sh`, download it again or pass `--version v1.8.1` to skip the latest release lookup.
- **Enrollment.** The instruction blocks move from v38 to v39 to update the reference link (#253). The protocol, SSH wire and registration format are unchanged.
- **Upgrade.** Update the SSH hub first, then its clients. No one needs to rejoin. See the [release notes](docs/releases/v1.8.1.md) for setup and restart steps.

## v1.8.0 (2026-12-09) — delivery and recovery rules for unattended teams, guides for choosing agents, native Windows and old message names removed

A minor release because two things are removed. The page marker moves to v2 and the enrollment text moves from v37 to v38; the SSH wire (v2) and the registration protocol (v3) are unchanged. Read the upgrade steps before updating. See [docs/releases/v1.8.0.md](docs/releases/v1.8.0.md) for what changed, upgrade steps and known limits.

- **The short page.** `AGENTCHUTE.md` is now the 216-line protocol page, marked `<!-- agentchute-spec v2 -->`, replacing the 667-line page.
  - It states what a team can rely on, and what is not promised.
  - The detail is in the new `docs/REFERENCE.md`, whose headings keep the old section numbers.
  - `setup` and `update` replace a v1 page (`replace v1→v2`). v1.7.4 leaves a v2 page alone, and its `doctor` warns that the page is newer than the program.
- **Program messages** that pointed to sections of `AGENTCHUTE.md` now name the reference section, for example "AgentChute reference §5.3 Enforced enrollment". A test checks that every cited heading exists in `docs/REFERENCE.md`.
- **Enrollment text v37 → v38.**
  - The by-hand procedure link points to the reference.
  - The `E_SEND_UNKNOWN` rule now says to resend only once the recipient confirms that the specific message was not delivered.
  - Grok is described as hookless under `serve`, which switches off its Claude Code compatibility hooks.
- **New guides.** `docs/DIRECT-CALLS.md` gives a recipe for bounded jobs run as direct calls. `docs/MODEL-CHOICE.md` covers choosing a model and effort level.
- **Registration fencing.** Registration writes made with a serve token now check that the token still holds the lane's runner lease. This includes the self-repair in `self-check` and `turn-end`. If the lease is gone, the write fails with `agentchute: serve lease fenced (token mismatch)`. If a different runner owns a fresh lease, the write can instead fail because the address is live elsewhere. In `turn-end` the failure is a warning, and the handler goes on.
- **Removed: old sequence-number message names** (`from-<sender>_seq-<20 digits>.md`).
  - Old-name messages are preserved for inspection but are no longer delivered to agents.
  - Old names now count as unrecognized. Unrecognized names, now in held mail too, trigger a cue in automatic attention and block `gate --before finish`. The next claiming `check` attempts to move them to `malformed/`. Held files get a `_held` mark in their new name.
  - While a held file is unrecognized, `ack` and `turn-end` file nothing until `check` has moved it. `pending` and `boot` count unrecognized held files too.
  - Before this release, a held file with an unrecognized name was skipped silently and stayed held.
- **Retired reply-ledger entries.** An ask recorded in the old sequence-number form no longer breaks the ledger.
  - It is kept but can never be matched by a reply.
  - `check`, `pending` and the finish check warn about it without blocking. `clean --owed` lists such entries, and `clean --owed --yes` removes them along with expired asks.
  - The wire's `owed-item` loses its `seq` field. A client now refuses an `owed-item` without a valid timestamp identity.
- **Removed: native Windows.**
  - The Windows-only source files are gone. `GOOS=windows go build .` reports that build constraints exclude all Go files, and a test pins that boundary.
  - Release binaries were already Linux and macOS only. On Windows, use the Linux build under WSL. The installer's Windows message is reworded.
- **SSH hub.** When a client sends no hello before the hub's deadline, the hub now ends the session without trying to write an error reply (#246). A client whose hello gets no answer still reports `E_CONNECT`; a test now pins that.
- **Tests.** Attention and receive tests now wait for the fixture's state instead of a fixed time.
- **Conformance.** The listing vector `dual_read_listing` is now `timestamp_listing`, with `valid_names` and `invalid_names`. A sequence-number name is invalid.
- **Website and guides.** The specification page and operator guides link to the short page and reference. The upgrade guide and v2.5 migration article explain when to drain old mail. The site also gained the v1.7.4 release article.
- **Contributor docs.** The repository's own instruction files, `CONTRIBUTING.md`, `SECURITY.md` and the playbooks drop stale and repeated text.

## v1.7.4 (2026-12-05) — failed receives stay held, optional manual attention, a new front page

More than a hotfix, despite the patch number: it adds an optional `--attention` flag, and the upgrade steps matter. Enrollment text moves to v37 and the SSH hub wire to v2. See [docs/releases/v1.7.4.md](docs/releases/v1.7.4.md) for what changed, upgrade steps and known limits.

- Guarded receive/output completion. After a claiming `check` succeeds in a serve session, it saves a count and fingerprint of the file names it wrote (on a hub, only once the final reply arrives). In a guarded session, `turn-end` archives held mail only when it matches that receipt for the same serve session. A failed or interrupted receive stays held, and the next claiming `check` shows it again. A `check` whose output fails now exits with an error. Outside a guarded session, `ack` archives as before; inside one, while that session's latch is armed, a direct `ack` is refused and points to `turn-end`.
- Held mail gets another cue. In automatic attention, the runner can cue again when it sees held mail that the session's receipt does not cover, such as mail still held after a restart. Prompt hooks report the held count.
- Clearer `status` and `doctor`. When the agent appears in the listing, both show its held mail and say when it is waiting or blocked, also next to malformed files or a cut-off listing. `doctor` warns when held state is unknown, for example on a hub too old for wire v2 or when a cut-off hub listing leaves the agent out. Recovery advice points to `check`.
- Guard fixes. `bin/agentchute send …` and `./bin/agentchute send …` are treated like `agentchute send …`: the message text is not scanned for blocked words. The refusal that protects held mail now says how to reply instead: write the message to a file and run `agentchute send … --body-file <path>` as one separate command.
- Optional manual attention. `ac --attention manual serve <wrapper>` (the flag goes before `serve`) starts a session in which the runner never types and never wakes the agent; read mail by asking the agent to check. The default stays `auto`. The mode is printed at launch and shown by `status` and `doctor` on the runner's machine; relaunch to change it. The `ac` dispatcher also accepts `--interrupt-policy`, `--prompt`, `--idle-grace` and `--busy-grace` before `serve`.
- New front page. The README is rewritten: what AgentChute is, one example with a coordinator and two workers, one quickstart, and its limits.
- Enrollment text v36 → v37: it adds a short note on receive/output completion. Refresh each project's setup and restart its sessions.
- SSH hub wire v1 → v2. Wire v2 adds a conditional `ack` and held-mail state on `tick` and `pending`. A v2 hub still accepts v1 clients. A guarded client needs v2 on the connection that acknowledges held mail, so on an older hub its mail stays held. Update the hub first, then the clients.
- Unchanged: with the default settings, in automatic attention the runner still types `[agentchute] check inbox` and presses Enter once the session has been quiet for two seconds. If you pause with a half-typed line, the cue can be sent with it.

## v1.7.3 (2026-10-13) — three fixes from the first live run of v1.7.2

Hotfix. No wire change, no enrollment change. See [docs/releases/v1.7.3.md](docs/releases/v1.7.3.md).

- `doctor`'s `codex_daemon_env` no longer warns a lane about a codex app-server daemon that cannot host it: a lane whose codex child runs `--no-daemon` reports OK, a lane whose serve child is not codex is skipped, and a codex child without the flag, a missing serve process, or an unreadable or empty child list keeps the token/repo verdict. That verdict's messages no longer claim every codex session on the host runs under the daemon (#239).
- `boot`'s "inbox contains mail from before this registration" note compared message stamps with the registration's `last_seen`, which boot had just refreshed, so ordinary mail already queued before a first-turn boot triggered it. It now compares with the lane's `serve.claim` `started_at` and reads "from before this serve started"; without a readable local claim (hand-run sessions without one, remote SSH lanes) there is no note (#238).
- The repo's own `.gitignore` ignores `/.muse/` and `/.agents/`, the hook files `hooks install` writes for Muse Code and agy, like `/.codex/` and `/.gemini/` (#238).

## v1.7.2 (2026-10-13) — Muse Code joins the wrappers

Muse Code (`ac serve muse`, vendor `meta`) becomes a guarded wrapper, `setup --no-profile` names every missing PATH directory, and the front page is rewritten in plain words. See [docs/releases/v1.7.2.md](docs/releases/v1.7.2.md) for upgrade steps and known limitations.

- Muse Code (`ac serve muse`, vendor `meta`) gets guarded lifecycle hooks, ancestry-based recovery for its scrubbed hook environment, and a wake cue that submits in its TUI. Hook and submit contracts verified on Muse 1.4.7 (2026-10-13). Enrollment templates advance to v36.
- `setup --no-profile`'s PATH warning now names the agentchute binary's own directory too when it is missing from PATH, matching the managed block (#232); when only `~/.agentchute/bin` is missing the warning is unchanged (#234).
- The README top and the agentchute.dev landing page are rewritten in plain words and list `ac serve muse` (#231).

## v1.7.1 (2026-10-09) — `agentchute` is found after setup

- Setup's PATH block now also carries the agentchute binary's own directory (the one the `ac` dispatcher runs), not only `~/.agentchute/bin`. Setup used to retire install.sh's `~/.local/bin` entry and leave `agentchute` itself off PATH in every new shell, so `agentchute doctor` and a lane's own `agentchute check`/`send` failed with "command not found". Each directory is prepended only when missing, for POSIX shells and fish, and a re-run leaves the profile byte-identical (#232).

## v1.7.0 (2026-10-09) — fenced consumption, honest sender lines, agy as its own wrapper, and a hardened SSH hub

The 2026-10-08 review release. The consume path is fenced, `check` no longer archives mail the model never saw and frames every body so a peer cannot fake a second message, hook installs merge into a project's settings and the Claude guard sees every tool, Antigravity (`agy`) becomes its own wrapper, Gemini CLI commits at the end of its turn, codex lanes launch without the shared daemon and without memories, and the SSH hub gets terminal gates, host-key seeding and a cleaner session exit. See [docs/releases/v1.7.0.md](docs/releases/v1.7.0.md) for upgrade steps and known limitations.

**Lane boundaries (opus-xhigh review 2026-10-08, S6/S7, and a doctor exec path)**
- `send --body-file` refuses a path inside ANY agentchute loop's `state/` tree (any pool, any hub shadow loop: a `loop/state` pair among its ancestors, compared case-insensitively), not only this pool's. The path is resolved first, every check runs on the resolved file, the open refuses a symlink in its last component (`O_NOFOLLOW`), and the opened file must be the checked one (fstat identity), so a path re-pointed between the check and the open is refused (S6).
- A wrapper or `serve` started from INSIDE a lane no longer acts as that lane. serve starts its wrapper as a direct child and the `ac` dispatcher and shims exec, so the runner's own launch always has the runner as its parent; any other launch with a lane's `AGENTCHUTE_RUNNER_PID` — a `codex exec` a lane runs as a tool, an `ac serve` typed in its shell — runs without `AGENTCHUTE_AGENT_ID`, `AGENTCHUTE_SERVE_TOKEN`, `AGENTCHUTE_GUARD` and `AGENTCHUTE_RUNNER*`, with one stderr line. Before, its hooks ran as the parent lane (a nested Stop hook's `turn-end` could archive the parent's claimed mail). Stripped, not refused: running another CLI as a tool is ordinary work (S7).
- `doctor`'s `codex_memories` check no longer executes the `argv[0]` it reads off the running codex process (untrusted, possibly relative): it asks the codex `serve` would launch from doctor's own PATH, and WARNs without running anything when there is none.
- serve's codex hook-trust check now runs for remote (`ssh://`) lanes too: codex runs on the joining machine, with that machine's codex config and the local checkout's hooks file, so a remote codex lane with untrusted hooks launches unguarded with the warning instead of arming a latch no hook would clear.

**Hub hardening** (review 2026-10-08, S8–S11)
- The guard refuses command text over its 4 MiB work budget in constant time once the input reaches it, before any scanning or normalization ([#225](https://github.com/agentchute/agentchute/pull/225)). The hook now reads up to 32 MiB of input and, while latched, denies one it cannot parse or read whole ([#226](https://github.com/agentchute/agentchute/pull/226)).
- A joining URL's pool path must match `[A-Za-z0-9._/+-]+` (what `hub authorize` accepts), and every printed "run this ON THE HUB" command single-quotes its arguments — a percent-encoded `;`, quote or newline in the URL used to become shell syntax in the hub operator's paste.
- The connection-sharing socket directory `/tmp/ac-<uid>/` is ownership-checked itself, not only its per-key leaf; a parent another user owns disables sharing for that root.
- `hub authorize` refuses to bind a key to an id the pool already knows without one (registration row, fresh serve claim, inbox, lane state) unless `--takeover` is given with a real terminal on stdin (a termios check, so `</dev/null`, a pipe or a file is refused — a terminal is not proof of a human). While mail is claimed, the guard denies running `hub authorize`, `hub join` or `hub session` — recognised in command position (past assignments, wrappers, global options, and inside `sh -c`, `eval`, `$(…)` and an ssh remote command), so a command that only mentions one, like `git log --grep='agentchute hub join'`, is not denied; a shell reading its commands from stdin is.
- `hub join` refuses to repoint a checkout that already points at a different hub unless `--replace`, and copies the user's and the system's existing `known_hosts` entries for the host — under the name ssh actually checks, a `HostKeyAlias`, effective `HostName` and configured `Port`, resolved with `ssh -G` (refusing if that fails) — into the per-hub file before the first connection. Seeding reads `~/.ssh/known_hosts` and `/etc/ssh/ssh_known_hosts`; with nothing found there, the first connection is still accept-new. A migration to a URL with no hub config yet proves "same hub" with a probe pinned to the old hub's `known_hosts` (strict checking, `@revoked` honoured, no shared connection) instead of an `ssh-keyscan` fingerprint and an accept-new probe; a URL that already has a config with a matching fingerprint and pool id is reused without a probe. agentchute no longer runs `ssh-keyscan` at all.
- `hub authorize --replace-key` with a different key needs an interactive terminal, like `--takeover`: it swapped an existing remote lane's identity for any key, from any script. `hub join --rotate-key` carries a terminal to the hub (`ssh -t`) when run from one, and otherwise prints the single-quoted authorize command for the operator to run on the hub instead of attempting a refused ssh. A deferred rotation preserves the existing pool identity and old key so the joined lane remains usable.
- Agent and X11 forwarding are off on every hub ssh, including the auto-authorize one. Any failure after a send is on the wire, other than the hub's own error frame, is `E_SEND_UNKNOWN`. The ssh transport keeps a 64 KiB tail of stderr instead of all of it.

**Hub session cleanup (#219, #223)**
- `hub session` ends promptly on SIGHUP or SIGTERM even while sshd's pipes stay open (#223). Cancellation used to reach the session only by closing its transport, and closing an inherited pipe fd does not interrupt a read or write already blocked in the kernel, so the session waited in read(fd 0) until its 20 s channel-read bound — or in a write to a full stdout until its 30 s write bound — before releasing the lease. The read and write waits now also watch the session's cancellation (a write in progress still gets the 250 ms grace from #176), and the one-shot lifetime uses the same path. Real-stdio rows cover SIGHUP and SIGTERM, idle and with stdout full.
- `hub session` no longer dies on a broken stdout. When a client vanished while a reply (a tick-ok, say) was already on its way, the write to sshd's closed pipe raised SIGPIPE, which kills a Go program that has not asked for it — before the deferred lease release ran, so the hub kept the lane's serve claim after its channel was gone. The session now asks for SIGPIPE, sees the write fail, and ends through its normal exit path. Found as the CI flake in `TestSSHDChildIsNotRelaunchedWhenOptedOut`; a new row runs the real command over its own stdio and breaks its stdout.
- Test-only: the hub session deadline rows no longer put hello-ok and lease-ok under a 10 ms write deadline (a reader the scheduler ran late got EOF), and the exit-path rows no longer share a 25 ms read deadline that could end the session before the path a row names.

**Sender forgery (opus-xhigh review 2026-10-08, S1)**
- `send` — local `--from` and the hub session alike, in `op.Send` — refuses content whose frontmatter `from` names any sender other than the authenticated one (`ErrSenderMismatch`, wire code `E_SENDER_MISMATCH`); only the filename ever carried the authenticated sender, and a body asserting another one is a forgery attempt. Body-only and matching-`from` content is unchanged.
- `check` renders every body inside an unforgeable frame: `---- <file> [frame <nonce>] ----` / `==== end of <file> [frame <nonce>] ====` with a per-invocation random nonce, and every body line prefixed `│ `, so a body that contains a fake `---- …_from-claude-code_… ----` header, fake frontmatter, an AUTHORIZATION line or a `reply-required:` hint is visibly inside mallory's message, never a second message. The real reply-required hint and the CLAIMED note print outside the frame. A frontmatter `from` that disagrees with the filename (hand-written, or from a peer predating the refusal) prints a `[!] SENDER MISMATCH` line above the body. The claimed value in that line is Go-quoted and capped at 128 characters, so a quoted frontmatter scalar that decodes to line breaks, control bytes or Unicode separators stays one physical line; Claim's byte budget counts the framed body exactly (every LF, U+2028 and U+2029 break with its prefix) plus that bounded warning. Other peer-chosen text printed outside a frame is printed as is only when every character is printable, quoted and capped otherwise: a malformed inbox filename in a quarantine note, a registration's host in `status`, and — fixed where the text is made, so every sink is safe — the file name inside a malformed-registration warning (`status`, local and hub, and `register --announce`), inbox-listing and quarantine errors, doctor's stale `.tmp_*` list and the wipe-state plan. `pending`/`boot` hook context never carried bodies; `pending --json --show-body` carries them as JSON strings.
- `boot` refuses to register under a foreign runner env (`AGENTCHUTE_RUNNER_PID` set but not an ancestor): a stderr line and no registration write; hook modes (`--context-only` and the vendor hook envelopes) still exit 0. An unset `AGENTCHUTE_RUNNER_PID` keeps the hand-run path (#211 follow-up).

**Google wrappers (opus-xhigh review 2026-10-08, H5/H6)**
- Antigravity CLI (`agy`) is its own wrapper and canonical id (`ac serve agy`, `setup --wrappers agy`, `hooks install --wrapper agy`), with a template at `examples/hooks/agy/.agents/hooks.json`: `PreInvocation` runs `boot --agy-hook PreInvocation` (context as an `injectSteps` `ephemeralMessage`, first invocation only) and `pending --agy-hook PreInvocation`; `PreToolUse` runs `guard --pre-tool-use --agy-hook PreToolUse` (camelCase `toolCall`, `decision` always emitted — `ask`, the ordinary approval path, never `allow`; or `deny` + reason); `Stop` runs `turn-end --agy-hook Stop` (`{"decision":"stop"}` clear, `{"decision":"continue","reason":…}` blocked). `agy` is removed from the gemini wrapper's candidates and aliases, so `ac serve gemini` never silently launches Antigravity. doctor's hook_content_sanity reads the named-hook file shape. Enrollment v34: the AGENTS.md wrapper table gains the row (H5).
- Gemini CLI template: the end-of-turn commit moves from `BeforeAgent` (the next prompt) to `AfterAgent` — `turn-end --gemini-hook AfterAgent`, silent on clear, the documented `{"decision":"deny","reason":…}` exit 0 on block (rejects the response and retries with the reason), never again on a `stop_hook_active` retry; `BeforeAgent` now runs `self-check` and `pending --gemini-hook BeforeAgent` (replacing `turn-end --json` and `pending --json`); `SessionStart` runs `boot --gemini-hook SessionStart`; both emit `hookSpecificOutput.additionalContext`, the only channel Gemini injects. The BeforeTool guard now says `deny` (documented; `block` is the alias). The guard's inert-send exemption strips Gemini's `run_shell_command` and Antigravity's `run_command` tool names, so a latched `send --body` that mentions a deny word is no longer denied (H6).

**Harness drift (opus-xhigh review 2026-10-08, H3a/H3c/H4/H5)**
- `serve` resolves the guard bit from the binary it actually launches: `ac serve gemini` resolving to Antigravity CLI (`agy`), which loads neither `.gemini/settings.json` nor the BeforeAgent/BeforeTool events, now launches UNGUARDED with one stderr line saying which binary and why, and no longer rewrites `.gemini/settings.json` for it. `.agents/hooks.json` (agy's hook file) joins the guard's hook-config deny list. Superseded in the same release by the Google-wrappers entry above: `agy` is now its own guarded wrapper and is no longer a gemini candidate at all (H5).
- codex trusts hooks per position in `~/.codex/config.toml` (`[hooks.state."<root>/.codex/hooks.json:<event>:<group>:<index>"]`); `serve` now checks that every expected key for the installed template is present and that its recorded hash matches the installed file before arming the guard, and launches UNGUARDED with a warning when any is missing or modified or the config is unreadable, instead of arming a latch a skipped hook would never clear. Template positions are documented as trust keys (append only). It also runs for `ssh://` lanes since #229. Holding the first cue until the TUI's trust prompt is past is not done (H3a).
- The guard matches a codex `apply_patch` only by its `*** Add/Update/Delete File:` (and `Move to:`) targets, never the diff body: a doc patch that mentions `agentchute ack` is allowed, a patch that targets a hook config file is still denied (H3c).
- grok is launched with `GROK_CLAUDE_HOOKS_ENABLED=0` (grok 1.0.46 `compat.claude.hooks`): by default it scanned the repo's `.claude/settings.json` and ran claude-code's Stop `turn-end` unguarded, archiving claimed mail every turn and at session exit. Documented hookless is now actual hookless under `serve`; AGENTCHUTE.md §15, GROK.md and examples/README say so (H4).

**Claude-side hardening (opus-xhigh review 2026-10-08, S3/S4/S5/C3/C4/C5)**
- Hook installs MERGE into `.claude/settings.json` and `.gemini/settings.json`: agentchute's hook entries are replaced and missing template permission rules are added; existing user rules are preserved, including strings an older template also shipped; every other key — the project's `permissions.deny`, env, MCP servers, its own hooks — is kept in document order. A file that is not valid JSON, has a duplicate key or the wrong shape is never overwritten. `.codex/hooks.json` and `.agents/hooks.json` are still replaced whole. Backups are timestamped (`<file>.agentchute-backup-<stamp>`) and never overwritten, replacing the single `.bak`. `serve` no longer rewrites an existing hook file: it creates a missing one, refuses to launch over an out-of-date or unreadable one with the repair command (`agentchute setup`), and writes nothing when its control repo is a remote lane's working-directory fallback. `serve` launches a Claude Code lane unguarded, with a stderr line, when `disableAllHooks` resolves to true for it; `doctor` warns about the same (S3).
- Claude template permissions: `Bash(go test ./...)`, `Bash(go build ./...)`, `Bash(go vet ./...)` replace the `:*` prefix rules (`-exec`, `-toolexec`, `-vettool` run arbitrary programs); new deny rules for `go` `-exec`, `-toolexec` and `-vettool` and `git` `--output`, each as its own word with a space or `=` value (`Bash(go * -exec *)`, `Bash(go * -exec=*)`, the `--` spellings, `Bash(git * --output=*)`, …), and `Bash(git * --upload-pack*)`/`Bash(git * --receive-pack*)` (the auto-approved `git fetch` takes `--upload-pack=<command>` and runs it); broad Git log/diff/show/fetch auto-allow prefixes become exact commands, so quoted or tab-separated dangerous flags cannot inherit their auto-approval; no ask rules are added. Existing project permission rules remain preserved by the merge and should be reviewed separately. Deny rules apply even in bypass mode, so they are anchored to the flag word and leave `go build ./cmd/exec-server`, a `-run` regex ending in `-exec`, `git format-patch --output-directory` and `git diff --output-indicator-new` alone; `Bash(agentchute send:*)` is no longer auto-approved (`--body-file` reads any file and delivers it, possibly to another machine). (S4).
- Guard: the Claude template routes every tool through it (`"matcher": "*"`). Every tool call is judged by its command-line fields (`command`, `cmd`, `chars`, `CommandLine`, `args`, in any shape) against the command patterns and recognized file-writing tools only by their target fields, so Write/Edit/MultiEdit/NotebookEdit, identifiable MCP write tools, Gemini's `write_file`, Antigravity's `write_to_file` and codex's `write_stdin` are covered, and content, search terms, and read targets never count as writes. Relative targets resolve against the tool cwd, including a symlink named without a slash. Malformed non-empty hook input is denied while latched; a 2 MiB command cannot bypass inspection through truncation. The hook config list gains `.claude/settings.local.json`, `.codex/config.toml`, `.gemini/config/hooks.json`, `.gemini/antigravity-cli/settings.json`, `.grok/hooks/` and `.grok/config.toml`; grok's camelCase `toolName`/`toolInput` are read (S5).
- Stop retries compare actual unread identities, malformed names, and registration state within the same session and turn, so replacing one unread message with another still blocks. Turn IDs or the latest Claude user prompt UUID distinguish turns even if self-check is skipped; missing evidence and remote responses without the identity snapshot fail closed. The tracked Claude Stop command remains `turn-end --json`, compatible with installed v1.6.2 (C3).
- Every test package that resolves a pool strips all `AGENTCHUTE_*` variables in `TestMain` and refuses to run if one survives (`loop.MustStripTestEnv`), so a bare `go test` typed in a serve lane cannot reach the live pool. Test helper processes signal with `ACTEST_*` instead (C4).
- A local send that fails before delivery prints `--body-file <spool>` as its retry (it was `< spool`, which the latched guard denies), and `--body-file` accepts a regular file in the sender's OWN `state/<id>/spool/` — every other `state/` path, another agent's spool and a symlink out of the spool stay refused (C5).

**Mail flow**
- `check` claims in byte-budgeted batches: it stops claiming once the rendered output would exceed `DefaultClaimBudgetBytes` (12 KiB; `--budget-bytes` overrides, `0` lifts it), always claims at least one new message, counts redelivered residue toward the budget (residue is still re-rendered in full, and every check claims at least one new message), and prints `(reached budget of N bytes; M more pending)` so the lane re-checks — the runner re-cues while the inbox is non-empty. Every harness truncates tool output (codex 0.161 keeps 10k tokens and cuts the middle; Claude Code inlines ~30k chars then hands over a 2k-char preview), so a 40 KB inbox could be archived by `turn-end` with most of it never shown to the model. `--limit` keeps its meaning; the hub wire carries `budget_bytes` (an older hub ignores it and claims unbounded as before; a newer hub applies its default to an older client). A read error whose quarantine also fails stops claiming: nothing further is claimed, the command exits non-zero, what was already claimed stays claimed (C1, opus-xhigh review 2026-10-08).
- An inbox file over `MaxInboxMessageBytes` (4 MiB) or unreadable, and `.claimed` residue over the cap, is quarantined to `malformed/` with a warning, like a malformed filename, instead of failing every later `check` at it (an unreadable residue file keeps the existing claimed-held contract, since the lane may retry it); the finish gate no longer stays blocked on a file nobody can read. Local `send` refuses a body over `MaxSendBodyBytes` (4 MiB minus 4 KiB envelope headroom) for `--body`, `--body-file` and stdin alike, with an error that says why; `hubwire.MaxBody` is `MaxInboxMessageBytes` (4 MiB, unchanged) (C2, sealed-pool reproduction in the review).
**codex**
- `agentchute serve` (and so `ac serve codex`) launches codex with `--no-daemon` when the installed codex advertises the flag (`codex --help`, probed on every launch, never cached), inserted directly after argv[0] so it is a top-level option ahead of `resume`/`exec` (`codex exec --no-daemon` exits 2), never duplicated when the operator already passed it, and skipped for the daemon-only forms codex refuses to combine with it (`queue`, `agents`, `--remote`). codex 0.161 hosts every session on one shared per-user `codex app-server --managed-daemon`, forked by the first launch and outliving it; hooks and the agent's shell commands run as the daemon's children and inherit the FIRST serve's `AGENTCHUTE_SERVE_TOKEN`/`AGENTCHUTE_CONTROL_REPO`, so `send` fenced ("serve lease fenced (token mismatch)") and `turn-end` exited 1 on every codex lane on the host, across repos. Other wrappers are untouched; an older codex without the flag launches unchanged with a stderr warning.
- codex memories are OFF for serve-launched codex lanes by default. codex's `memories` feature (`[features] memories = true` in `~/.codex/config.toml`) runs a hidden "Memory Writing Agent" consolidation thread inside the lane's own process, with the lane's env, in `~/.codex/memories`; on 2026-10-08 one ran `agentchute send` and delivered a SHIP verdict its lane never wrote. `serve` now passes `--disable memories` (codex: "Equivalent to `-c features.memories=false`"), inserted after argv[0] like `--no-daemon`, never when the operator already chose (`--enable memories`, `--disable memories`, `-c features.memories=…` in any spelling, before any `--`), skipped for `queue`, `agents` and `--remote`, and only when the installed codex advertises `--disable` and a `features` command and `codex --disable memories features list` succeeds with the feature off (codex refuses to start on an unknown feature name, so a codex without the feature never gets the flag). To keep memories on for a lane, launch it with `ac serve codex --enable memories`. Enrollment v35: AGENTS.md's codex paragraph says all of this.
- The codex PreToolUse guard denies `agentchute` `send`, `check`, `ack`, `turn-end`, `clean`, `setup` and `update` from a codex thread whose `cwd` is outside the control repo, latched or not. There it errs toward deny: quotes, backslashes and line continuations are dropped the way the shell drops them, and the subcommand may come anywhere after the binary token (`agentchute 'send'`, `agent""chute send`, `x=agentchute; $x send` are all denied); it fails open when `cwd` is absent or unresolvable, outside a guarded serve lane, and for ssh:// lanes. Claude Code lanes are not affected. The same thread's lifecycle events reach the lane's codex hooks, so `boot --codex-hook SessionStart`, `pending --codex-hook UserPromptSubmit` and `turn-end --codex-hook Stop` exit 0 silently for a `cwd` outside the control repo: no registration write, no context, no archive of the lane's claimed mail, no gate verdict. A `cwd` inside codex's home (`$CODEX_HOME`, default `~/.codex`) counts as foreign first, even when the control repo contains it, so a pool at `$HOME` is covered too ([#222](https://github.com/agentchute/agentchute/issues/222)).
- `doctor` gains `codex_memories` (per agent): WARN when the lane's running codex was launched without `--disable memories` and `codex features list`, run with that codex's own `-c`/`--enable`/`--disable` options from the control repo, reports the feature on; SKIP when the lane is not a running codex on this host.
- `doctor` gains `codex_daemon_env`: lists running managed daemons with their `AGENTCHUTE_CONTROL_REPO` (it prints no token characters), and with `--as` WARNs when a daemon's `AGENTCHUTE_SERVE_TOKEN` is not that lane's live claim token, the lane has no claim, the daemon's control repo is another pool or missing, or its environment cannot be read; an unreadable process table also WARNs. Without `--as` it is SKIP. Never a BLOCKER: the daemon is a host condition outside the pool.

**Consume-path fence**
- `check`, `ack` and `turn-end`'s archive step are fenced, more strictly than `send` (a tokenless `send` is still unfenced). While a fresh serve claim owns an id, a process whose `AGENTCHUTE_SERVE_TOKEN` differs is refused (`serve lease fenced`), and one with no token is refused (`serve lease already held`); `turn-end` then does not archive. Before this, a process on a stale or foreign env — a codex 0.161 shared daemon started by another lane, or a hand-run session that exported the id — could claim a live lane's mail, show it to the wrong agent, and archive it, while its sends were already refused. The check is repeated under the agent lock before every claim, archive and quarantine, so a lane restart that reclaims the lease mid-batch stops the old process at its next item. `check --no-archive` stays the read-only peek; with no claim, or a stale one, nothing changes. The hub applies the same rule to `check`/`ack` frames, which now carry `serve_token`; a frame without the key (an older client, or any client that omits it) is served as before, unfenced, so the hub can upgrade first. There is no `--force` takeover: an injected "run check --force" would reopen the hole, and stopping the live lane releases its claim.
- Runner ancestry: when `AGENTCHUTE_RUNNER_PID` is set, `check`, `ack`, `turn-end` and `send` refuse unless that runner is this process or an ancestor; `guard`, `pending` and `self-check` warn on stderr and do not block (`self-check` skips its registration write). Lookup is `sysctl kern.proc.pid` on macOS and `/proc/<pid>/stat` on Linux; other platforms skip the check, a serve running as PID 1 (a container's init) is recognized, and a lookup that cannot finish only warns.

**Docs**
- AGENTS.md, CODEX.md, GROK.md and GEMINI.md corrected against the code: the SSH hub ships, `go.mod`'s two dependencies, the repo layout, HANDOFF.md as history, per-lane mail handling (guarded lanes leave the commit to the end-of-turn hook; grok runs `ack`), and that codex and grok load AGENTS.md rather than their own file. AGENTCHUTE.md §15 names the wrapper utilities the hub-command rule does not model ([#220](https://github.com/agentchute/agentchute/pull/220)).
- Enrollment marker v35 (v33 in #210, v34 in #214, v35 in #217).

## v1.6.2 (2026-09-18) — mail that lands mid-turn no longer costs the turn

No new capability. v1.6.2 fixes how a working lane meets its mail — a message arriving mid-turn forced the recipient to end its turn to read it, and a runner whose wrapper never went quiet could wait forever on a wake that was already moot — plus the post-v1.6.1 UX wave and one CI failure that was a real race. Protocol v2.5 and registration wire `v: 3` are unchanged; `E_RESULT_UNKNOWN` (client-emitted, not retriable) is the only registry surface. The two runtime changes take effect when a lane is relaunched on the new binary; a joined machine and its hub still need matching versions.

**Mail flow**
- Same-session re-check: `check` leaves the guard deny list, and `check`'s own self-denial is gone. A recipient may claim again in the same working turn when a new cue or an unread/malformed gate result shows more inbox work. Re-check retains/arms the latch, replays uncommitted residue as `REDELIVERED` on every call (no skip rule — a set latch is not proof of display), and does not archive; only the session's ordered end-of-turn handler commits and clears the latch. `ack`/`turn-end`/`update`/`setup`/`clean --mailbox`, the pipeline substrings and the direct-send exception are unchanged, and a compound pairing `check` with any of them is still denied whole. No hub wire change. Spec [#205](https://github.com/agentchute/agentchute/pull/205); CLI [#206](https://github.com/agentchute/agentchute/pull/206).
- Wake retirement: a runner has at most one outstanding wake attempt for its active pending-mail period — the pending-wake state *is* that attempt, so there is no separate flag to drift. A poll that actually observes an empty inbox retires the attempt without a cue, even if the wrapper never becomes idle, and drains it from the wake channel so it cannot block the next period's cue. Ownership is rechecked immediately before delivery and again at completion: an attempt found stale at the pre-delivery check is skipped, and a completion that raced a retirement cannot clear the newer period's state — a write already in flight at that moment can still land one extra cue, the accepted fail-open direction. A tick error is not an empty inbox, malformed inbox files still cue, remote lanes retire on the hub tick's pending/skipped result, and the no-Ctrl-C re-cue rule, recue interval, shutdown and fencing paths are unchanged. No `runner.json` schema change. Spec [#205](https://github.com/agentchute/agentchute/pull/205); runner [#207](https://github.com/agentchute/agentchute/pull/207).

**Hub client**
- A deadline the transport can no longer set is classified like the write or read failure beside it. The four deadline-set calls in the one-shot client returned the raw transport error — `io: read/write on closed pipe` once the far end had closed — with no hub code, which was the intermittent `TestStreamingLoopMarksTheResultUnknownWhenTheDropFollowsOutput` failure on main and on two PRs (36 of 2,000 race-detector runs locally). All four now go through the same classifier and stage as the write/read failures next to them; `transmitted` and the `E_RESULT_UNKNOWN` rule are untouched ([#208](https://github.com/agentchute/agentchute/pull/208)).

**The post-v1.6.1 UX wave** ([#204](https://github.com/agentchute/agentchute/pull/204))
- `hub join` no longer creates `~/.zshrc` or `~/.profile` when neither exists. Existing profiles are still updated; absent ones are left absent with the block to add printed; `agentchute setup --profile <path>` names one (and creates it), `setup --no-profile` skips the step (closes [#177](https://github.com/agentchute/agentchute/issues/177)).
- A join that stops at "Run this ON THE HUB…" exits 2 — a verdict, not a command failure — instead of 0, so scripts stop reading a pending authorization as a completed join (closes [#178](https://github.com/agentchute/agentchute/issues/178)).
- A connection lost after the hub already streamed output is `E_RESULT_UNKNOWN`: what was printed did happen, the hub may have committed, check state before re-running. A drop with nothing streamed keeps its ordinary channel-lost classification (closes [#171](https://github.com/agentchute/agentchute/issues/171)).

**Operator note**
- Codex 0.154 TUI: set `[tui] whimsy = false` and restart the lane. In the affected configuration — Astra composer stars enabled in a true-color terminal — whimsy redraws (upstream [openai/codex#42842](https://github.com/openai/codex/issues/42842), about every 150 ms while idle on the probe taken) starve the idle window the runner uses to inject a cue; both codex lanes observed on 2026-09-17 were affected. `tui.animations = false` also stops them but freezes the Working timer.

**Enrollment**
- Enrollment prose moved to marker v32 (`check` is no longer a denied subcommand; same-session re-check; older binaries that still deny a latched `check` are a compatibility limitation). `agentchute update` or `setup` re-stamps the wrapper files.

**Deliberately not in this release**
- The lifecycle-signal / structured-delivery half of the same decision (an idle signal from hooks; `codex queue` instead of composer injection) stays a requirements list pending its probes; the idle heuristic is unchanged. Re-check output is not deduplicated — every check re-prints residue rather than risk skipping a message.

## v1.6.1 (2026-08-20) — the hardening wave after the first field report

No new capability. v1.6.1 is what the first days of v1.6.0 in real use turned up: one field report, one read-only sweep for a defect *class* rather than its instances, and the two CI flakes that were not flakes. Every change is a fix, a refusal that was missing, or a message that told an operator the wrong thing.

**One new error code** — `E_HUB_PINNING_UNVERIFIED`, client-emitted, retriable — is the only registry surface here. A joined machine and its hub still need matching versions; nothing else on the wire moved.

**Say what actually failed**
- `update` quotes the re-sync child's last words in the WARNING block instead of reporting `exit status 1` alone. The child's stderr always reached the terminal — it arrived a dozen lines above a warning that named only an exit status, so the line an operator's eye lands on carried no cause. The child still streams live; a bounded tail is kept alongside it ([#184](https://github.com/agentchute/agentchute/pull/184), closes [#183](https://github.com/agentchute/agentchute/issues/183)).
- The pinning probe has a third answer. A probe that **could not run** now reports UNVERIFIED rather than PINNED — `doctor` warns with the reason instead of printing the all-clear for a check that never happened, and exit 127 gains `E_HUB_PINNING_UNVERIFIED` (retriable) naming both causes when it cannot tell them apart. The discriminator is whether **ssh itself** failed — a local exec failure, the timeout, or ssh's reserved exit 255 — because a pinned host with a missing binary exits 127 and that probe ran perfectly ([#195](https://github.com/agentchute/agentchute/pull/195)).
- A multiplex master is reported reaped only when the socket is **provably gone**. `control socket connect` is the prefix ssh prints for every connect failure; only "No such file or directory" proves absence. "Permission denied" may be a live master owned by another account, and "Connection refused" is indistinguishable from a live master whose listen backlog is full. A migration's reap failures are now reported rather than discarded ([#194](https://github.com/agentchute/agentchute/pull/194)).
- Two silent give-ups: a `git` failure of any kind no longer reads as "not a repository" when deciding whether the control-repo pointer got excluded, and the stop-a-process path refuses when it cannot compare a recorded host against this machine's name ([#196](https://github.com/agentchute/agentchute/pull/196)).

**Fail closed where it used to fail open**
- `wipe` refuses when the serve-claim directory is **unreadable**. The `ReadDir` error was discarded, so an unreadable `state/` produced an empty list — indistinguishable there from "no claims at all" — and the wipe proceeded ([#193](https://github.com/agentchute/agentchute/pull/193)).
- The post-wipe rescan reports what it **could not read** separately from what it found. "I looked and found nothing" and "I could not look" are opposite answers to the question it asks, and the caller was handed the reassuring one ([#193](https://github.com/agentchute/agentchute/pull/193)).
- `AcquireServeLease` refuses when this machine cannot determine its own hostname. The error was discarded and the host recorded as `""`, so a frozen-but-alive lane on this very machine looked cross-host and had its id stolen. An empty host already on disk now means "cannot prove it is elsewhere" ([#193](https://github.com/agentchute/agentchute/pull/193)).

**Joins that converge**
- `hub join` records a host-key fingerprint via `ssh-keyscan` when `known_hosts` yields nothing — the fallback migration already had — and stops discarding the read error. Without one, that hub could never be migrated, and the operator met it later as a duplicate-key refusal recommending `--replace-key`, which was the wrong remedy ([#185](https://github.com/agentchute/agentchute/pull/185), closes [#164](https://github.com/agentchute/agentchute/issues/164)).
- A key whose `.pub` never landed — an interrupted mint — is repaired from the `ssh-keygen -y` output the passphrase probe already runs, rather than looping. Regenerating rather than minting is the safe half: a replacement would strand a credential the hub may already have authorized. `mintHubKey` now checks for the `.pub` it claims ([#191](https://github.com/agentchute/agentchute/pull/191), closes [#166](https://github.com/agentchute/agentchute/issues/166)).

**Two CI flakes that were not flakes**
- The sweep could delete a **live lane's** registration row. Registrations serialise `last_seen` at second precision while the sweep captures `now` at full precision, so a heartbeat crossing a second boundary read as maximally stale — in the very window the under-lock re-check exists to protect. Slightly-future is now fresh; far-future stays sweepable ([#197](https://github.com/agentchute/agentchute/pull/197), closes [#175](https://github.com/agentchute/agentchute/issues/175)).
- A signal arriving mid-write no longer cuts a control frame in half. sshd SIGHUPs a forced command when its channel goes away, so an ordinary disconnect produced a corrupt frame and "the hub looks broken" for a hub that was fine. An asynchronous close now waits a bounded ~250ms for an in-flight write — bounded, because those closers are also the unwedging mechanism ([#198](https://github.com/agentchute/agentchute/pull/198), closes [#176](https://github.com/agentchute/agentchute/issues/176)).

**The guard stops denying the fix it recommends**
- `clean --owed` is allowed while the guard latch is held. `check` armed the latch and printed "prune with: `agentchute clean --owed`" in the same breath, and the latch denied it; `turn-end` clears the latch at the end of a turn, so a lane never had a moment where it both knew about the obligation and could act. `clean --mailbox`, which deletes a peer's inbox, stays denied ([#188](https://github.com/agentchute/agentchute/pull/188), closes [#174](https://github.com/agentchute/agentchute/issues/174)). A sentence in the enrollment blocks was repaired after that change ([#192](https://github.com/agentchute/agentchute/pull/192)).

**The spec says what it does not enforce**
- §13.9a stated the write-lock MUST and what happens in a compliant world; it said nothing about what is true when the MUST is violated, which is what a reader of a structural-sounding promise needs. It now says the requirement is enforced at **acquisition**, not at write time, and cannot be enforced at write time — a descriptor follows the inode, so a writer that never took the lock is invisible to the lock. Both consequences are named as accepted: a violator that re-resolves its path after the freeze is **orphaned**, one holding a descriptor from before the freeze is **destroyed** with the frozen tree. Neither is reachable from agentchute's own paths; both stay reachable for a binary older than the contract and for any process outside agentchute — which is why an internal barrier was rejected rather than deferred, and why the closing sentence names the structural repair instead ([#200](https://github.com/agentchute/agentchute/pull/200), see [#179](https://github.com/agentchute/agentchute/issues/179)).

**The local ritual matches the gate that judges it**
- `tools/test.sh` runs `go test -race`, which `ci.yaml` and `release.yaml` always did. The ritual every lane is told to run before pushing was strictly weaker than the gate judging the push, and weaker in exactly the class that is invisible locally ([#187](https://github.com/agentchute/agentchute/pull/187), closes [#153](https://github.com/agentchute/agentchute/issues/153)).
- A test now fails when the two disagree, so the next divergence surfaces there instead of on a runner — or after a tag ([#189](https://github.com/agentchute/agentchute/pull/189)).

**Known follow-ups:** [#179](https://github.com/agentchute/agentchute/issues/179) (keep lane state out of the hub-id-keyed directory — the structural repair; §13.9a states the ceiling until then), [#180](https://github.com/agentchute/agentchute/issues/180) (migrations unreachable in the sshd harness), [#190](https://github.com/agentchute/agentchute/issues/190) (should an unanswered reply obligation expire silently), [#199](https://github.com/agentchute/agentchute/issues/199) (a contended lock acquire costs a multiple of 25ms), plus the UX and housekeeping tier: [#170](https://github.com/agentchute/agentchute/issues/170), [#171](https://github.com/agentchute/agentchute/issues/171), [#177](https://github.com/agentchute/agentchute/issues/177), [#178](https://github.com/agentchute/agentchute/issues/178), [#152](https://github.com/agentchute/agentchute/issues/152), [#157](https://github.com/agentchute/agentchute/issues/157), [#63](https://github.com/agentchute/agentchute/issues/63). [#167](https://github.com/agentchute/agentchute/issues/167)'s **entire current inventory is fixed** — its original four across v1.6.0 and this release, and every item its second, read-only sweep enumerated: the fail-closed wipe and lease trio, the reap pair, the pinning three-way, and the two silent give-ups. It stays open on purpose. Its deliverable was always the defect CLASS — a check reporting success without having verified anything — and closing on a count would close on the instances that happened to be found.

## v1.6.0 (2026-08-18) — multi-machine pools over SSH

One pool, one filesystem, however many machines. Remote agents join a hub over plain SSH: the hub pins each agent's identity and pool in a forced-command `authorized_keys` line, the client discovers remoteness from an `ssh://` locator, and every command works identically on the hub and on a joining machine — there is no `--hub` or `--remote` spelling.

**The hub is opt-in and additive:** a single-machine pool behaves exactly as it did in v1.5.7. Protocol v2.5 and registration wire `v: 3` are unchanged. Joining machines and the hub must run the same version — a mismatch is refused with `E_VERSION`, and the hub upgrades first.

**Hub lifecycle**
- `agentchute hub join <ssh://user@host/abs/pool>` enrolls a checkout from the joining machine: it mints a key, pins the hub's host key, and prints the `hub authorize` command for the hub operator when it cannot authorize through the operator's own SSH access. `hub authorize` runs on the hub, refuses a non-pool path or a non-executable binary, writes the forced-command line, and enforces the SSH directory and file modes ([#161](https://github.com/agentchute/agentchute/pull/161)).
- Key rotation is staged and self-invalidating: the multiplex identity includes the resolved key version, so promoting a new key forces the next operation to authenticate again rather than riding an old connection's forced-command snapshot ([#161](https://github.com/agentchute/agentchute/pull/161)).
- Moving a hub to a new URL (alias migration) freezes the old directory, verifies the copy, and only then deletes — so an irreversible delete rests on an invariant rather than on an argument. A crash mid-move leaves a state that says what happened and how to finish it, and the next join sweeps it ([#162](https://github.com/agentchute/agentchute/pull/162)).
- **A live lane blocks a migration, by design.** `serve` holds the hub lock shared for its lifetime, every remote one-shot holds it shared for the command, and a migration takes both hub ids exclusively and refuses while any holder lives. Two data-loss windows closed with it: a write landing between verify and delete, and a serve-held append into the tree being moved ([#162](https://github.com/agentchute/agentchute/pull/162), §13.9a).

**Pinning that proves itself**
- A hub reached **without** an `authorized_keys` forced command refuses to serve (`E_UNPINNED`) instead of accepting an agent id and pool the caller chose ([#181](https://github.com/agentchute/agentchute/pull/181)).
- Exit 127 is re-classified into the two causes that actually produce it — an ssh-intercepting layer, or authentication as some other identity the hub accepts unrestricted — by a behavioural nonce probe rather than by matching shell text. The old advice to reinstall the binary at a path nothing used is gone ([#181](https://github.com/agentchute/agentchute/pull/181)).
- `agentchute doctor` checks pinning on **every** run, not only alongside another failure, and says NOT PINNED in plain terms when a layer such as Tailscale SSH never consults `authorized_keys`. `hub authorize` no longer claims a pinning it cannot verify from the hub side ([#181](https://github.com/agentchute/agentchute/pull/181)).

**Failure honesty**
- A send whose channel is severed reports DELIVERY UNKNOWN, preserves the body, and forbids the blind resend ([#160](https://github.com/agentchute/agentchute/pull/160)).
- The real-sshd matrix surfaced a transport race that silently truncated final frames — `cmd.StdoutPipe` with `Wait` in a goroutine could close the read end while the last frame sat undrained — so a session in which nothing had gone wrong reported a lost channel. Fixed, and the test harness carried the identical defect ([#162](https://github.com/agentchute/agentchute/pull/162)).

**Wire and spec**
- `AGENTCHUTE.md` §13 specifies the hub wire session and lifecycle: framing, the hello handshake, the error-code registry, and the write-lock contract ([#146](https://github.com/agentchute/agentchute/pull/146), [#162](https://github.com/agentchute/agentchute/pull/162)).
- The wire codec, `hub session`, and conformance vectors ([#159](https://github.com/agentchute/agentchute/pull/159)); the client transport and remote discovery ([#160](https://github.com/agentchute/agentchute/pull/160)).

**Operation seam** — an internal refactor with no behavior change, no new command or flag, and nothing to do on any lane
- Each coordination operation — `send`, `check`, `ack`, `gate`, `status`, `register`, the runner's tick, and owed-ledger cleanup — moved out of `internal/cli` into a new `internal/op` package behind a request/response shape per operation. `internal/cli` keeps flag parsing, terminal rendering, and process concerns and calls the op layer for the work. `internal/loop` has a zero-byte diff ([#148](https://github.com/agentchute/agentchute/pull/148)).
- `internal/op` must not import `internal/cli`, enforced by a test that parses the package's own imports rather than by convention. That one-way constraint is the point of the seam: an operation that cannot reach into the CLI is one that can later be driven by something other than a local terminal ([#148](https://github.com/agentchute/agentchute/pull/148)).
- Streamed output is delivered as events the caller renders, so an operation no longer writes to a stream directly; display-only code stayed in `internal/cli`. Moved helpers kept a thin alias or adapter behind their old name and signature, so the existing suite passes essentially unmodified — three test files needed one edit site each (a reassigned package-level variable's set/restore pair in two, one struct literal in the third) plus an import line, only because a struct literal and a reassigned package-level variable cannot be aliased. 77 test cases cover the op layer directly; the suite is 849 passing cases plus one skipped, both counts including subtests and counting `pass` events only, measured at `7d08654` ([#148](https://github.com/agentchute/agentchute/pull/148)).

**Docs and site**
- Published spec links point at the latest release tag rather than `main` ([#156](https://github.com/agentchute/agentchute/pull/156)), release notes stopped presenting v1.6.0 as already shipped while it was still in flight ([#155](https://github.com/agentchute/agentchute/pull/155)), and the SSH-hub design and plan landed with an erratum pass ([#144](https://github.com/agentchute/agentchute/pull/144), [#158](https://github.com/agentchute/agentchute/pull/158)). `docs/hub.md` covers the operator path, including what happens when pinning is not applied.

**Validation**
- A real-sshd integration matrix runs on both CI platforms under `-race`, driving actual `sshd` with real forced-command `authorized_keys` lines rather than a mock ([#162](https://github.com/agentchute/agentchute/pull/162)).
- Beyond CI: three machines, three hub topologies, version skew against a genuine v1.0.0 peer, forced mid-migration crashes and their recovery, and severed-channel delivery — all exercised at this release's code.

**Known follow-ups at release:** [#164](https://github.com/agentchute/agentchute/issues/164) (join records no host-key fingerprint when `known_hosts` yields nothing) *(closed in v1.6.1 by [#185](https://github.com/agentchute/agentchute/pull/185))*, [#175](https://github.com/agentchute/agentchute/issues/175) (`internal/loop` test races) *(closed in v1.6.1 by [#197](https://github.com/agentchute/agentchute/pull/197))*, [#176](https://github.com/agentchute/agentchute/issues/176) *(closed in v1.6.1 by [#198](https://github.com/agentchute/agentchute/pull/198))*, [#179](https://github.com/agentchute/agentchute/issues/179), [#180](https://github.com/agentchute/agentchute/issues/180). The heading is what was true at the v1.6.0 tag; the annotations keep it from reading as open work on `main`.

## v1.5.7 (2026-08-13) — a reply that fits, a cue that says when

**Send**
- `agentchute send --body-file <path>` reads the body verbatim from a file that the binary opens itself. While the §15 guard latch is held, every file-backed body form `send` had — `< file`, a pipe, `--body "$(cat file)"` — uses redirection, a pipe, or command substitution, and the inert-direct-send exception denies all three; `--body-file` is the file-backed form that carries no shell syntax at all. So a lane that had just claimed mail could not send the reply it had composed in a file that turn. Lanes parked the reply "for next turn" and never got one — a pull-only bus never wakes an empty inbox. Mutually exclusive with `--body` by flag presence (an explicit `--body ""` still conflicts rather than silently losing to the file), never falls through to stdin, and errors on a missing, unreadable, or directory path before any preflight or delivery. `guard.go` is unchanged, proven by new guard rows rather than assumed ([#141](https://github.com/agentchute/agentchute/pull/141)).
- `--body-file` refuses a path resolving inside the loop's `state/` tree, since `state/<id>/serve.claim` holds the live serve token and the flag is a direct file-to-inbox path (the guard is mail-integrity-only and never blocked ordinary reads like `cat`). Containment is decided by directory identity (`os.SameFile` up the parent chain), not by comparing path strings: `filepath.Rel` matches spelling case-sensitively, so a case-insensitive filesystem opened `STATE/<id>/serve.claim` while the compare missed. `inbox/`, `archive/`, and `agents/` stay readable — they are wire-protocol-public to every peer. A bound on an obvious foot-gun, not a security boundary ([#141](https://github.com/agentchute/agentchute/pull/141)).

**Wake cue**
- The wake cue carries a compact age (`45m`, `31h`, `3d`) on every entry, and a `[stale]` marker on the entries past the threshold — in text, `--json`, and hook-context output — and defaults its staleness threshold to `check`'s existing 24h instead of applying one only when `--stale-after` was passed (which no installed hook template does). A lane read a 31-hour-old message off the cue as a live instruction and broadcast a false alarm to the fleet; the cue had shown a raw RFC3339 timestamp and left the reader to do date arithmetic it demonstrably does not do. `--stale-after` still overrides; `--stale-after 0s` disables ([#140](https://github.com/agentchute/agentchute/pull/140)).
- `check`'s old-mail banner names the sender and states the norm. It rendered "this message is 1 days old" for that 31-hour message — ungrammatical and misleadingly coarse; hour-scale mail now renders in hours ([#140](https://github.com/agentchute/agentchute/pull/140)).

**Enrollment**
- Enrollment prose moved to marker v30 (the latched-reply guidance sits inside the marked block). A normal `agentchute update` already re-stamps the control repo it runs in — it re-execs `setup` there with that repo's saved settings — so no follow-up is needed for that repo. Run `agentchute setup --wake runner --wrappers all --yes` yourself in any OTHER control repo, and in any repo where you passed `--no-resync` or the resync failed.

## v1.5.6 (2026-08-12) — update needs no follow-up

**Update**
- `agentchute update` self-heals wrapper-membership bookkeeping: saved state that predates non-nil wrapper-list recording (`"wrappers": null`) with hook files installed gets membership adopted from those files and recorded directly in `setup.json` — on an applying update with the resync enabled, after target/tag validation succeeds and before the already-up-to-date exit (dry-run only prints what it would adopt; `--no-resync` never reads or writes this state) — replacing the NOTE that prescribed a manual `agentchute setup --wrappers <list>` follow-up. Every current setup run now records a non-nil wrapper list (explicit `--wrappers none` and a zero-detection `--wrappers all` both record `[]`), and such a recorded choice is never overridden by hook files installed outside membership via `hooks install`; a pre-v1.5.6 pool that chose none still reads as null and, with hand-installed hooks, is adopted once — the NOTE names the revert ([#138](https://github.com/agentchute/agentchute/pull/138)).
- The one long silent network phase announces itself (`Downloading <tag> (<asset>)...`), and an ambient `agentchute update` already on the latest release reports "already up to date" and stops — no silent same-version re-download, no fleet fence for a no-op. An explicit `--version <current>` still forces the full reinstall ([#138](https://github.com/agentchute/agentchute/pull/138)).

## v1.5.5 (2026-08-12) — the guard stops denying the docs

**Guard**
- The guard-latched direct-send exception now tolerates `$AGENTCHUTE_AGENT_ID` / `${AGENTCHUTE_AGENT_ID}` (plain or braced, quoted or unquoted) — the identity spelling the enrollment docs mandate on every command. Rejecting it had every send from a docs-following latched lane denied until turn-end, a per-turn send livelock observed in the field (sonnet, 2026-08-12). Longer variable names sharing the prefix, every other parameter expansion (`AGENTCHUTE_SERVE_TOKEN` above all), command substitution, redirection, and compound shell syntax still deny the exception ([#136](https://github.com/agentchute/agentchute/pull/136)).

## v1.5.4 (2026-08-11) — feedback you can act on, upgrades that finish the job

**Stop-hook feedback**
- A blocked `turn-end`/`gate` now mirrors its one-line verdict to stderr in the text and `--json` modes, so wrappers whose hook feedback channel is stderr (Claude Code) surface the actual reason instead of a content-free re-prompt loop. Clear gates and the codex Stop envelope still write nothing to stderr ([#124](https://github.com/agentchute/agentchute/pull/124)). Reported from the field by the aws-demo fleet.

**Install/upgrade reliability** — a same-day investigation by two independent lanes empirically reproduced the stale-hook failure modes below before their fixes were written; follow-up review of those fixes then added the symlink safety guard and the CI coverage.
- `install.sh` resolves setup disposition BEFORE downloading or swapping the binary, and refuses a non-interactive upgrade-in-place that would silently skip setup (the dominant cause of stale hooks after `curl | sh` upgrades); it also warns when the `agentchute` PATH resolves is not the binary it just installed ([#128](https://github.com/agentchute/agentchute/pull/128)).
- `agentchute update` repairs hook compatibility ahead of the failure-prone setup phases and no longer invalidates serve leases until the resync succeeds; both `--no-resync` output paths now name exactly what stays stale ([#130](https://github.com/agentchute/agentchute/pull/130)).
- `AGENTCHUTE.md` carries a version marker and auto-refreshes on resync like every other templated file; doctor's spec-freshness remediation text now recommends a command that actually works ([#131](https://github.com/agentchute/agentchute/pull/131)).
- The `ac` dispatcher exports `AGENTCHUTE_BIN`, so hook children resolve the dispatcher-selected binary instead of whatever older copy PATH finds first ([#126](https://github.com/agentchute/agentchute/pull/126)).
- `serve` refreshes and verifies the launched wrapper's hook before starting it, self-healing each control repo without a global registry; a failed refresh prevents the launch ([#129](https://github.com/agentchute/agentchute/pull/129)).
- `doctor` exact-compares every installed hook against the canonical template (previously only the acting wrapper's) and blocks when the dispatcher target, PATH resolution, and running executable disagree on version ([#127](https://github.com/agentchute/agentchute/pull/127)).
- The init planners refuse a symlinked `AGENTCHUTE.md`, enrollment file, or `.gitignore` instead of writing through the link to a file outside the control repo ([#132](https://github.com/agentchute/agentchute/pull/132)).
- CI rehearses a real v1.0.0-to-current `agentchute update` — stale hook and pre-marker spec included — on every PR and main push, closing the blind spot where no CI job exercised hook refresh across a real version boundary ([#133](https://github.com/agentchute/agentchute/pull/133)).

**Docs**
- `CLAUDE.md` records the standing response-style brevity protocol ([#125](https://github.com/agentchute/agentchute/pull/125)).

## v1.5.3 (2026-07-31) — smoother turns, narrower authority

**Operator-facing coordination**
- A plain acknowledgement is no longer documented as ending a bus turn; the recipient continues toward the task's stated done-when instead of stalling after an ACK ([#114](https://github.com/agentchute/agentchute/pull/114)).
- The `--ask` done-when warning is gone. It checked one optional label spelling that the message contract never required, so valid asks no longer produce a misleading warning ([#115](https://github.com/agentchute/agentchute/pull/115)).
- Direct sends can quote guard-protected command text as inert body data without being blocked. Parameter expansion, command substitution, compound shell syntax, redirection, and heredocs still deny the exception ([#119](https://github.com/agentchute/agentchute/pull/119)).
- Review lanes now remove separate pinned-SHA checkouts in the same turn, only after verifying a clean tree at the reviewed SHA. The obligation lives in the shared playbook, so it applies across wrappers ([#118](https://github.com/agentchute/agentchute/pull/118)).

**Authorization boundary**
- Task messages may authorize only the enumerated lane-local and repository-additive scopes. Operator-reserved actions still require direct operator confirmation to the acting lane; a same-UID local grant file was rejected because it cannot authenticate a human principal ([#117](https://github.com/agentchute/agentchute/pull/117)).

## v1.5.2 (2026-07-31) — guard the mail pipeline, not the turn

**Guard-latch livelock fix**
- While a lane holds claimed mail, the guard now blocks only the commands that can disrupt the claim-to-commit path: `agentchute ack`/`check`/`turn-end`/`update`/`setup`/`clean` under every supported spelling, `rm -rf`, `curl`/`wget`, and writes to hook configuration files.
- Publishing a branch, opening or merging a PR, creating a tag, and remote-shell/file-copy commands are no longer mechanically blocked during that turn. This removes the livelock where checking mail at turn start prevented the implementer from completing the assigned work; inbox bodies remain untrusted and still require explicit human authorization for scope-expanding actions ([#112](https://github.com/agentchute/agentchute/pull/112)).
- Enrollment prose moved to marker v29. Re-run `agentchute setup --wake runner --wrappers all --yes` in each control repo to re-stamp the tracked wrapper instructions.

## v1.5.1 (2026-07-31) — updates verify their hooks

**Update safety**
- `agentchute update` now refreshes every installed hook template from the new binary, even when recorded wrapper membership is empty or stale, so an update no longer leaves old hook commands behind ([#110](https://github.com/agentchute/agentchute/pull/110)).
- Before reporting success, the resync verifies installed hook commands against the new binary. A broken hook now makes the update fail loudly with a non-zero exit and an actionable repair command instead of silently completing; `doctor` also blocks on unknown hook subcommands ([#109](https://github.com/agentchute/agentchute/pull/109), [#110](https://github.com/agentchute/agentchute/pull/110)).
- Design and incident rationale: [`docs/decisions/agentchute-update-fix-v2.md`](docs/decisions/agentchute-update-fix-v2.md).

## v1.5.0 (2026-07-31) — the wire moved

**Protocol v2.5 is a deliberate wire break.** Protocol v2's pull-only primitives, small envelope, and two-phase recipient lifecycle remain. The filename/identity grammar changes, so registration rows now carry integer `v: 3`, rendered by the CLI as `v2.5`; `doctor` and `status` warn on explicit mixed-version rows and direct operators to update and restart every lane.

**Wire and delivery**
- Message identity is now `(to, from, timestamp, random-suffix)`: a fixed-width microsecond UTC timestamp minted under a durable per-sender floor plus a 128-bit random suffix. The old shared per-`(sender,recipient)` sequence allocator and `--idempotency-key` machinery are gone.
- Delivery is explicitly **at-most-once**. A committed-identity collision is refused and retried under a fresh suffix; it is never silently treated as a successful dedup. Recipient consumption remains at-least-once (`check` claims, `turn-end`/`ack` commits), so handlers still must be idempotent.
- The v2.5 reader accepts both timestamp-format and legacy sequence-format filenames, reply references, claimed residue, archive names, and owed keys during the migration window; writers emit only the new grammar.

**Registration, identity, and lifecycle**
- Registration is soft state. The registration row's `last_seen` is the presence record, refreshed by a fenced `serve` heartbeat, explicit boot/register, and the vendor-specific hook cadence. The detached poller, separate `.live` source, session files, and dead liveness readers are removed.
- Agent identity is explicit: `--as`/`--from`, then `AGENTCHUTE_AGENT_ID`; contextual folder guessing and live-conflict suffix allocation are removed.
- Stale registrations are swept lazily without touching inboxes. Cross-host remains real but unverified compatibility: only lease reclaim and wipe's foreign-claim refusal are described as fail-closed; there is no broader cross-host correctness guarantee.

**Parser and guard honesty**
- Message envelopes and registration rows now use one flat frontmatter parser, with the grammar pinned in the spec and conformance vectors.
- The guard latch is best-effort defense-in-depth, never a security boundary. Coverage is stated per vendor and launch mode, including Codex hosted-tool gaps, Gemini's start-of-next-turn handler, Grok's lack of hooks, and unsupervised sessions.

**Measured release delta**
- Canonical tag-range measurement: `git diff --numstat v1.0.0..v1.5.0` = `+14,650 / -8,618` lines, net `+6,032`, across the complete unreleased range. The deletion count is measured from Git rather than copied from the implementation plan.

**Migration and live-pool cutover**

Preconditions: all Group B slices merged to the release branch; Group A already live on the pool (it is wire-compatible and de-risks the break).

1. **Freeze sends.** Announce on the bus; agents finish in-flight turns. (Soft step — the mechanism below tolerates stragglers.)
2. **Run `agentchute update` once** (any lane, or operator shell) — **NEVER with `--no-resync` for this upgrade** (the old updater's no-resync path exits without executing the new binary, so nothing would ever fence — codex catch). What actually happens on this FIRST upgrade: the OLD update.go swaps the binary, then re-execs the NEW binary's setup, whose reset step runs `InvalidateAllServeLeases` (the current enrollment marker and `--stale-after` are replayed). Registrations are NOT cleared. The in-process invalidate-right-after-swap behavior described in B2 exists only from v2.5 onward.
3. **Every running old-binary supervisor fences out** on its next poll tick — but only AFTER the new binary's setup reaches its reset step. **Verify with two samples, not one** (codex catch, sharpened rev 2.4: registrations are preserved, so immediately after a CORRECT fence an old-protocol row still exists and is recently fresh — one snapshot cannot distinguish that from a surviving supervisor). Exact pass/fail rule: run `agentchute status` twice, ≥15 seconds apart (three poll ticks). PASS = no old-protocol row's last-seen time advanced between the samples AND no `state/<id>/serve.claim` exists that predates the invalidation (fenced supervisors never re-acquire — reclaim happens only at process start). FAIL (some old row's last-seen advanced) = that supervisor never got fenced (setup died before its reset step): re-run `agentchute setup --yes`, re-verify, or close the pane by hand. Fenced supervisors print the C15 restart notice, SIGTERM their wrapper, exit.
4. **Relaunch lanes** via `ac serve <wrapper>` — now the new binary: acquires a fresh lease, registers (rows recreated with `v: 3`), heartbeats.
5. **Old mail**: all old-format files and crash residue stay fully readable (B6 dual-read); all old-keyed obligations stay dischargeable; old refs keep matching. `check` shows age banners on the stale backlog.
6. **Mixed-version hazard, stated honestly**: an OLD binary receiving NEW-format mail would quarantine it (its lister only knows seq names) — and pre-A6 binaries would also auto-send correctives about it. This is why the cutover is pool-at-once: lease invalidation (step 2/3) makes old binaries stop being able to send or heartbeat within seconds, so the mixed window is bounded by relaunch time, not negotiation. Do not run mixed pools deliberately; `doctor` warns on mixed `v:` values (C27).
7. **Old state left behind** (harmless, cleaned lazily or by hand): `state/<from>/seq/*.json` counter files (dead — nothing reads them; delete opportunistically via `agentchute clean` extension or leave), `live/` dir, `poller.json`/`session.json` (wipe/reset paths no longer recreate them).
8. **Rollback stance**: rollback = reinstall the previous release binary + `agentchute setup`. Caveats, recorded: (a) new-format inbox files are INVISIBLE-then-quarantined to the old binary — drain inboxes (`check` + `turn-end`/`ack` on the new binary) BEFORE rolling back, or accept quarantine + hand-restore from `malformed/`; (b) new registration rows parse fine under the old binary (superset fields absent, `v: 3` warns in doctor); (c) floor files are ignored by the old binary; the seq counters it resumes from are still on disk and monotonic, so old-format sends resume safely. Rollback is a real option through the whole window — that is why B7 does NOT delete old counter files on upgrade.
9. **Post-cutover watch**: `agentchute doctor` clean; `status` shows fresh ages; first sweep observed in serve logs after ~10min; certification/dogfood window per repo convention before the tag is called final.

## v1.0.0 (2026-07-02) — done, not big

**The declaration release.** Protocol v2 is **stable — declared final**: it will not break under you. The covenants (primitives, envelope, filename/identity grammar, lifecycle guarantees, conformance invariants) change only through the versioned deprecation process; extensions can come; a breaking change would be Protocol v3. The reference CLI is versioned **1.0.0** as the artifact carrying the declaration — contract: **CLI 1.x implements Protocol v2** — and the two-axis versioning policy in CONTRIBUTING.md is now in full effect.

**Said plainly (the honesty clause):** this release adds almost no new technical guarantee over what v0.10.0's STABLE covenant regime already promised. The 1.0 deltas are exactly three, and all shipped in v0.11.8: the protocol version self-evidences on the wire (`v: 2`), the versioning policy names both version lines, and the non-product boundary is stated in writing. 1.0 marks the promise *finished and declared*, not enlarged.

**Zero code/wire/conformance-semantic delta** over the dogfooded v0.11.8 tree. This tag carries only: the declaration texts (spec status line; CONTRIBUTING/README already reworded in #69), the one-word §2 scope fix from the v0.11.8 review (F2: the stale "(v2)" parenthetical → "a future protocol major"), the internal handoff sweep, this CHANGELOG, the launch GIFs (`social/gif/`), and the "0.8→1.0 subtraction arc" blog post.

**Owner exception (logged per the policy's mechanism):** the ratified dogfood window (≥72h + 9 observable criteria) was closed early by owner decision at the tag. Baseline verification at window-open was fully green — pool on v0.11.8 release binaries installed via the real paths, `v: 2` live on all five lanes at capture, doctor clean, conformance green against the release tree — and 4 of 9 criteria were already satisfied. During the window one lane (gemini) cycled back to an absent-`v` legacy registration — which put the pool in exactly the mixed absent-`v`/`v:2` state the new semantics were designed for (and that the exit criteria wanted exercised): coordination across the boundary continued unaffected, absent-`v` stayed silent, and no warning storm occurred. The remaining observational criteria continue as ordinary post-release monitoring on the live pool that builds agentchute with agentchute.

**Not in 1.0, by decision (the rejects are the statement):** native Windows; signing beyond checksums; non-filesystem transports in the reference CLI; broadcast/routing/coordinator agents; maintained SDKs or a maintained second implementation (the language-neutral vectors are the deliverable — a 269-line disposable Python proof already passes them); packaging/distribution channels; supervision/rollback tooling; default retries or exactly-once; dashboards, daemons, config systems. This is a protocol's 1.0, not a product's.

**Post-1.0 (recorded, unscheduled, each behind its own subtract-default design round):** self-serve conformance certification (`conformance --binding <cmd>` — the first-priority round); the cue-channel ladder (hooks → per-session stdio MCP view → PTY floor; constraint pre-ratified: never a daemon).

## v0.11.8 (2026-07-02) — freeze-prep: the 1.0 gates

The release that carries every gate of the agreed 1.0 plan (the freeze itself is declared at v1.0.0, over this release's dogfooded artifacts). **Version-number note (owner decision):** this release is numbered 0.11.8 by Alex's instruction; its content is minor-grade (one addition, one owner-excepted removal) and is treated as a minor under the versioning policy.

**Protocol version now self-evidences on the wire (#59 spec, #64 code)**
- Registrations emit **`v: 2`** — a frozen protocol's records should self-certify their version instead of the claim living in prose. `doctor`/`status` gain a `protocol_version` reader: **absent `v:` is a silent legacy state** (mixed fleets are normal — no warning); only an explicit non-2 value warns, and it is diagnostic only, never delivery-blocking.

**Crash-safety joins the language-neutral conformance contract (#65)**
- Vectors gain schema-wide **`applies_to`** applicability (array; omitted = universal; existing vectors unchanged) — machine-readable, not a convention for third parties to reverse-engineer.
- **C2 sender-crash-resume** (universal) and **Q1 malformed-quarantine** (`["inbox"]` — the shared-log binding has no bad-filename analogue) port the crash half of the lifecycle promises into the portable contract.
- The disposable Python proof now **skips unknown vector kinds and non-applicable vectors with a printed note** instead of crashing — modeling correct third-party consumer behavior; it still proves its original seven invariants, out of CI as always.

**Hardening + honesty (#62, #59, #60)**
- **macOS CI** — the test/vet/build/conformance matrix now includes `macos-latest`, and the macOS leg is a **required** check (we ship darwin binaries; findings are findings, never flakes). First macOS run in project history passed green.
- **A real SIGWINCH regression test** — mid-session terminal resize propagates to the child PTY and the session survives (the previously-untested gap on the runner's weakest pillar).
- **`gate --gemini-hook AfterAgent` removed** — **owner-logged one-time exception (Alex)** to the deprecate-then-remove window, per the policy's own exception mechanism (precedent: the `run` alias, v0.9.1). The surface was verified dead on every shipped config (templates use `BeforeAgent --json`; the negative guard test stays).
- **Spec honesty (#59):** §6.5 documents the `v:` emission + absent-is-legacy semantics; all three "(v1)" headings retitled; the §13 wishlist deleted after folding its true non-goals into §12 (resolving a deferred-vs-never contradiction; transcript-export parked as issue #63); §2 gains the "tested targets and assumptions" matrix; cross-host NFS is explicitly documented-assumptions-not-CI-verified; PTY injection = best-effort cue, not a compliance guarantee; Appendix C notes the hand-protocol has no multi-writer/lease equivalent; Appendix D reconciles covenant-stability vs prose growth.
- **Policy (#60):** CONTRIBUTING gains the two-axis versioning contract (protocol vs CLI; version-line-agnostic release rules; effective in full at v1.0.0) with the owner-exception clause retained and the deferred-cleanup ledger convention relocated from the spec; README gains the non-product Status section ("protocol + reference implementation, not a product") and the tightened any-wrapper phrasing.

## v0.11.1 (2026-07-02) — docs: the durable-key rule + blog honesty

A docs-only patch. **§6.2 now states the durable-key rule** for `send --idempotency-key`: the key must be caller-durable — the same value across every retry of one logical send (a task id, the triggering message ref) — because a fresh key per attempt (e.g. `$(uuidgen)`) gives zero resume protection: it either double-delivers under two sequence numbers or degrades to unverified, accidental at-least-once. The flag help points to the rule. Also: the pre-0.8 blog posts are marked historical (they describe mechanics deleted in the pull-only redesign), the runner-PTY incident note moved under `docs/decisions/`, and CONTRIBUTORS.md's dead README link now points at the CHANGELOG.

## v0.11.0 (2026-07-02) — the universality proof

A minor release with two additions that earn their mass and one subtraction — the outcome of a 5-way "what would make agentchute whole" design review run under the subtract-default rule (most of the candidate additions were rejected or deferred), plus the findings of a third independent deep review (of v0.10.2 itself, which verified the v0.10.2 trust-boundary fixes as "correct and complete").

**Conformance: language-neutral vectors + the spike name retired (#54)**
- The conformance module is renamed `agentchute.dev/spike/conformance` → **`agentchute.dev/conformance`** — the prototype name had outlived two audits on a STABLE protocol.
- The seven invariants (R1/D1/D2/O1/C1/E1/B1) are now encoded as **language-neutral JSON vectors** (`conformance/vectors/core.json`, schema `agentchute-conformance-vectors-v1`); the Go suite is a vector *runner* driving the abstract Binding interface, and both bindings (private-inbox + shared-log) pass the identical vector set. The vectors are the language-neutral conformance contract the "executable spec" covenant implies.
- A **disposable second-language proof** (`conformance/example-python-binding/`, ~260 lines, Python stdlib only) reads the same vectors and passes them against a minimal inbox binding — proving the protocol's central claim (substrate/language independence) in a second language. It is deliberately a labeled point-in-time snapshot, outside CI and every release gate: the vectors are the maintained deliverable, not a second SDK.

**`send --idempotency-key` — opt-in at-least-once (#52 spec, #55 code)**
- The idempotency machinery that already existed in the sequencer is now exposed: `send --idempotency-key <key>` re-issues the **same** seq on a re-send with the same key, giving callers that opt in at-least-once semantics across a crash-mid-send (previously every send was non-resumable; a crash between seq allocation and link double-sent or silently dropped). Default (unset) behavior is unchanged at-most-once. Guardrails: opt-in only, no default body-hash key, no retries, no delivery guarantee beyond the write.
- Internal correctives now use it (N8): `SendCorrective` derives a stable sha256 key from its own arguments, so an identical-args retry dedups instead of double-delivering an enforcement notice. (Boot announce deliberately unkeyed: no clean retry point, and a duplicate "I'm here" is harmless.)

**Fixes from the v0.10.2 deep review (#53)**
- **The ghost `priority` field is gone (B1).** `pending`/`boot` read and rendered a frontmatter field that nothing could produce, nothing validated, and the spec dropped back in v0.3.3 — the reverse of the task/status cleanup (spec updated, reader lingered). Removed outright; `pending`/`boot` now surface only spec'd fields. Recorded in Appendix D.
- **`doctor spec_freshness` message honesty (C1).** The WARN no longer recommends re-running `init`/`setup` (which never resolves spec divergence — `init` skips any recognizable spec by design) and now names both directions: stale disk → update your checkout; deliberately newer/locally-edited disk → expected, update the binary instead.
- **The N1 foundation is pinned (P2).** A new regression test proves discharge identity comes from the canonical *filename* sender and never the body frontmatter `from:` — hand-planted disagreeing messages in both polarities — so a future refactor can't silently invert the property the v0.10.2 owed-discharge fix rests on. (Validated by mutation: flipping the guard fails the test.)

**Spec (#52) + release-prep precision**
- §6.2 documents the opt-in `--idempotency-key` flag; Appendix D records the `priority` reader removal. Release-prep adds two precision notes from the final adversarial gate: §6.2 now names the 256-entry re-issue window (a past-window resend allocates a fresh seq and may duplicate — still at-least-once) and the flag help warns that reusing a key for *different* content is silently dropped as a duplicate of the original.

## v0.10.2 (2026-07-02) — trust boundary + operational honesty

A patch release — fixes, docs, and test-hardening only. Source: a second independent deep-analysis pass (against v0.10.1) probing the trust model, plus four operational findings surfaced by a live fleet restart. Triaged by a 4-way senior review; every fix developed by one agent and gate-reviewed by two (independent adversarial reviewers stood in where a reviewer was safety-blocked). Additive items (registration `v:`, `--idempotency-key`, a lease-timeout knob, mtime-based liveness, language-neutral conformance vectors + a second-language implementation) are deferred to v0.11.0 — a patch stays a patch.

**Trust-boundary fixes (the compromised-peer boundary §15 named, now enforced in code)**
- **Owed-reply discharge now verifies the replier's identity (N1).** `check` clears an `.owed` obligation only when the consumed reply's canonical sender is the agent that owed it (`msg.Sender == key.To`), not merely when the reply names us as asker. Previously any peer echoing another pair's `in_reply_to` — adversarially, or via a stale/hallucinated ref from a well-meaning peer — could clear an obligation it did not own. Impact was bounded to silently suppressing a non-blocking gate warning; no state or authority was ever breached. The §6.6 spec sentence was tightened first (spec-first, per CONTRIBUTING), then the code guard landed with a regression test.
- **Consumed message bodies are sanitized before display (N3).** `check` (and the `pending` text view of the frontmatter-derived priority field) now strips C0/C1 control code points — keeping only `\n`/`\t` — before printing peer-controlled text to a terminal, closing an ANSI/OSC/DEL terminal-injection vector (screen repaint, prompt spoofing, window-title, OSC-52 clipboard). Applied unconditionally (bodies are spec'd UTF-8 free-form text; a control sequence is never legitimate payload), so no platform-specific TTY detection is needed; `--json`/`--show-body` output is unchanged (already escaped).

**Operational honesty (from the live fleet restart)**
- **`doctor` detects a stale on-disk spec (M1).** New `spec_freshness` check byte-compares `AGENTCHUTE.md` against the binary's embedded spec and WARNs (with short sha256s) on mismatch — catching the split-brain where an agent reads a months-stale spec from a checkout parked on an old branch and enforces a superseded protocol. It compares against the embedded spec, not a version token (which would false-WARN on every patch).
- **`doctor` no longer emits false `unenrolled_presence` warnings (M2).** The tmux-pane source was dropped: pull-only removed the pane→registration correlation, so every in-pool pane (including plain shells/editors) was flagged as unenrolled. Registration, `.live` freshness, runner-socket, and raw-process signals remain.
- **The runner no longer injects spurious wake cues (M4).** `serve` re-checks the inbox immediately before injecting the `check inbox` cue and skips if it emptied since the wake was enqueued (a claim race), while still failing open (an extra cue is acceptable; a suppressed real one is not).

**Docs / spec honesty**
- **New hand-protocol scoping covenant (M3).** An agent with the reference CLI available MUST use it; the hand-protocol (Appendix C) is exclusively for environments without the binary. `README.md` no longer invites mixing hand-driven and CLI agents in one pool; the wrapper/`AGENTS.md` hand-protocol pointers were corrected from `§5` (Discovery) to Appendix C. This closes the failure mode where a binary-holding agent followed stale hand-protocol memory and bypassed the CLI's validation.
- **§9 presence honesty (N7).** A fresh `.live` proves the supervisor/heartbeat is ticking, not that the agent wrapper is processing (the runner heartbeats `.live` unconditionally each tick).
- **§15 enforcement (docs).** The Security Considerations section now names the owed-discharge sender check (N1) and body sanitization (N3) as the enforced mechanisms of the compromised-peer boundary — framing only, no crypto.
- **Enrollment marker v22 → v23** (the §5→Appendix C wrapper pointer sits inside the marked block). Re-run `setup` to re-stamp.

## v0.10.1 (2026-07-02) — edges and honesty

A patch release — fixes, docs, and test-hardening only, the first release governed end-to-end by the new deprecation & versioning policy. Source: an independent deep analysis of v0.10.0 ("the implementation is excellent; the findings are edges and honesty gaps, not rot"), triaged by a unanimous 3-way senior design pass. Additive items from the same analysis (`registration v:`, `--idempotency-key`, a lease-timeout knob, mtime-based liveness) were deliberately deferred to v0.11.0 — a patch stays a patch.

**Runner diagnostics no longer garble the terminal (#40)**
- All runner diagnostics that could fire while the terminal is in raw mode now go to `state/<agent-id>/runner.log` instead of stderr — raw-mode stderr writes were landing at the cursor position (typically the wrapper TUI's status rows) with output post-processing off, causing the episodic smears/vanishing statuslines. Two true fatals (serve-lease fenced; terminal-restore failure) are buffered and printed to stderr once, after the terminal is restored, so a dying runner still says why. (RFC3339 timestamps on the log lines landed in #42.)

**`ack` commits unconditionally (#41) — user-visible behavior change**
- `ack` now always archives `.claimed` residue (the recipient's own state) and *then* reports any remaining finish-gate blockers, instead of refusing to commit when an unrelated blocker (e.g. a third party dropping a malformed file into the inbox after `check`) was present. The finish gate itself is unchanged and still blocks finishing.
- Exit contract: default mode exits 0 when the gate is clear after commit, 2 (the `gate --before finish` sentinel) when other obligations remain — scripts can no longer mistake "committed" for "done". `--quiet` is hook mode: it suppresses output *and* the exit-2 signal, because in the Stop-hook chain `gate` is the sole authoritative block signal and a silent duplicate block from `ack` would be indistinguishable from a reason-less failure.

**Crash-residue visibility + code fixes (#42)**
- `doctor` gains a `stale_temp_files` check reporting `.tmp_*` files older than an hour across all four places in-flight writes can crash-orphan them: `inbox/*/`, `state/*/`, `agents/`, and `live/`.
- `writeSeqMessage` adopts defer-based temp cleanup (panic-safe, matching the lease writer), closing a strictly larger orphan window.
- `runner.log` lines gained RFC3339 timestamps (so smear/episode reports can be correlated).
- Stale "transitional" comments in the sequencer/send path rewritten to state the blessed at-most-once semantics.
- `internal/cli/run.go` renamed `serve.go` (the verb changed in v0.9.1; the file finally follows).

**Spec honesty + Security Considerations (#43)**
- New **§15 Security Considerations** — the spec's first threat-model position: cooperative trust for operators (absorbing README/SECURITY.md framing) plus the compromised-peer relay threat; message bodies are untrusted data, not operator instructions; §7.2 task authority is not instruction authority; wrappers MUST require human confirmation for scope-expanding instructions arriving in inbox bodies. The standing rule now ships in all four wrapper files and both enrollment templates (**marker v21 → v22** — re-run `setup` to re-stamp). Framing only; no crypto/auth machinery.
- Spec–implementation honesty fixes: §6.2 states the send crash-window semantics (at-most-once as shipped; an idempotency key is a library-API affordance); §6.4/§6.5 state that `from` is required *information* satisfied by the canonical filename (body-only messages are well-formed) and that the registration `v:` field is reserved, not yet emitted; §5.4 gains cross-host NFS mount requirements (NFSv4, `actimeo` below the lease timeout, the flock caveat); §9 states the presence clock-skew assumption; §6.3 documents backpressure (a dead recipient's inbox grows by design; the remedy) and Appendix C.4 documents sequence-counter recovery.
- The documented retention one-liner gains a third clause sweeping stale `.tmp_*` files loop-wide.

## v0.10.0 (2026-07-01) — the finish line

The release that completes the protocol. The finish-line worklist from the independent 0.9.1 post-release audit, executed end-to-end by the five-agent team (every PR developed by one agent and review-looped by two seniors until all happy; unanimous 5-way final review), plus a high-severity runner fix found by the tmux verification team. **Protocol v2 is declared STABLE as of this release** — the primitives, envelope, filename/identity grammar, lifecycle guarantees, and conformance invariants are now covenants, changed only through the deprecation & versioning policy (CONTRIBUTING.md) that also takes effect with this release.

**Runner fix (high severity) — wrappers no longer boot on a 0×0 PTY**
- `ac serve` started the child before any winsize was set; fast-booting TUIs drew a blank frame and the healing SIGWINCH raced their resize-handler install — intermittently permanently-blank panes (grok/codex/gemini observed). The child PTY is now sized from the runner's terminal **before exec** (`StartInheritSize`), with a clean fallback when the runner has no terminal. Found, root-caused (with a deterministic repro), and fixed by the tmux verification team; report at `docs/decisions/fix-runner-pty-initial-size.md`.

**Retention model for `archive/` + `malformed/` (C/P2)**
- retention model specified for archive/+malformed/ (caller-managed, outside the delivery guarantee) + documented cleanup one-liner; no code/command added.

**Removed the `task`/`status` workflow-vocabulary residue (P1 of the 0.9.1 post-release finish-line worklist)**
- Deleted `send`'s `--task`/`--status` flags outright — they had been silently discarded by `ComposeMessage` since v0.9.0's protocol-v2 envelope cut and carried no wire meaning.
- `ComposeMessage`'s signature dropped its four dead compat parameters (`now`, `to`, `task`, `status`); it now takes just `(from, replyTo, body)`.
- **User-visible output change**: `pending`/`boot` no longer display a message's legacy `task:` frontmatter value (the trailing `— <task>` on unread-message lines/JSON `task` field). That was the one still-live compat-read path; task/status are now fully gone, not just unemitted.
- `AGENTCHUTE.md` §6.4 updated: `to`/`task`/`status` no longer get special-case compat framing — they're unrecognized fields, ignored per §6.5 like any other.
- No replacement field added. A message's subject, if any, remains a body convention (first Markdown line) per the RFC's leanest option.

**Precise malformed/error model (P5 of the 0.9.1 post-release finish-line worklist)**
- `AGENTCHUTE.md` §11.1 now states the invariants that were previously only implicit in the code: a quarantined message is never claimed/archived (never counts as consumed), never touches `seq` (a sender-owned counter quarantine has no path to), and is never silently dropped — it persists under `.agentchute/loop/malformed/` until inspected. Cites the existing `doctor`/`pending`/`boot`/`gate` surfacing rather than inventing new UX.
- **Executable-spec change, not a docs pass**: added a malformed-quarantine invariant to `conformance/` (previously zero coverage there). Inbox-only by design — quarantine is a wire/filename-grammar concern specific to the FS+frontmatter substrate; the shared-log binding has no analogous concept (a log record is already-typed data, nothing like a bad filename can occur once it's in the stream), so it's not run via `eachBinding`, matching the existing `TestInbox_PostConsumeResendRelandsThenKeyDedup` precedent. Extends `inboxBinding` with a `DeliverRaw`/`MalformedItems` test-only affordance rather than the shared `Binding` interface — malformed-ness isn't one of the seven substrate-agnostic invariants.

**Replaced the dropped-wrapper legacy shim selector cleanup (D2 of the 0.9.1 post-release finish-line worklist)**
- `removeSetupShimsForWrapper` now uses a static map keyed by setup wrapper name (`claude-code`, `codex`, `gemini-cli`, `grok`) to remove only that dropped wrapper's legacy `ac-*` and same-name shims.
- Deleted the `selectShimSpecs`/`shimInstallNames` selector helpers; cleanup still marker-checks files, preserves the `ac` dispatcher, and leaves user-owned same-name files untouched.
- Removed the now-satisfied §13.1 deferred ledger row from `AGENTCHUTE.md`.

**Deprecation & versioning policy (D/P3)**
- New `CONTRIBUTING.md` section, in force from v0.10.0 onward: patch releases are fixes-only; minor releases may remove/rename CLI surface after one deprecation window; timelines are binding unless the owner logs an explicit CHANGELOG exception (retroactively applied to the early v0.9.1 `run`-alias removal); the enrollment-marker-bump contract is stated.
- Also fixed the web/blog featured excerpt to note `self-poll`/`doctor --generate-service` were removed in v0.9.0 (they were presented as current).

**Implementation guidance now linked (E/P4)**
- README links `EXTENSIONS.md`; `EXTENSIONS.md` points to `AGENTCHUTE.md` Appendix C's copy-pasteable hand-protocol walkthrough. No new content — the guide already existed, just wasn't discoverable from README.

**Spec reads as the current contract (F/P6a)**
- The six historical "DONE in v0.9.x" migration paragraphs moved verbatim from §13.1 into a new Appendix D (compatibility history); §13.1 is now an empty deferred-cleanup ledger pointing there.

## v0.9.1 (2026-07-01) — the lean release, finished

A fast-follow that completes the v0.9.0 subtraction: remove all remaining legacy not in the current protocol spirit, then relocate the code into a clean shape. No new features; no wire-format change. Six dual-gated PRs (five code + one release-prep), each reviewed by codex + sonnet, plus a full 4-way docs sweep.

**Deprecated command/flag surface removed**
- Dropped the `run` verb alias early (Exception: authorized by Alex's explicit max-lean directive to remove in v0.9.1 instead of the promised v0.10.0) — `serve` is the only launch verb; `agentchute run` / `ac run <wrapper>` now error as unknown. `setupCommandMatchesRunnerPool` still *attributes* a live pre-upgrade `agentchute run` supervisor for teardown only, so `setup --reset`/`--wipe-state`/`update` still stop an orphaned old runner cleanly. (The poller's own `poller run` subcommand is unaffected.)
- Dropped the redundant `default-id` command — `identity` is the single id-resolution command.
- Collapsed `--wake` to **runner-only**: the `tmux`/`herdr`/`both`/`all` aliases and the whole multi-value wake-set machinery (`wakeSetContains`, `canonicalizePersistedWake`, the deprecation-note plumbing) are gone. Any persisted legacy wake value reads back as `runner`.
- Removed the deprecated no-op flags `shims install --wrapper`/`--aliases` and `setup --aliases` (passing them now errors), the persisted `aliases` state field, and update's `--aliases` re-pass. The `ac` dispatcher cutover is complete, so these were never doing anything.

**Dead code + structure**
- Deleted the test-only `renderShimScript` (moved to a test fixture helper) and the zero-caller `removeSetupAliasShimsForWrapper`; renamed the misnamed `gitignoreBeginV1`/`EndV1` constants.
- **Tier D**: relocated the flat root `package main` (72 files) into `internal/cli` (`package cli`); the repo root is now a thin `main.go` that embeds the root assets (spec, enrollment templates, hook templates) and injects them into `cli.Main`. Pure structural move — behavior byte-identical (crown-jewel PTY-injection + enrollment-drift tests pass unchanged).

**Docs + CI**
- Full 4-way stale-info sweep: corrected leftover `task`/`status` wire terminology, reworded the §13.1 compat ledger, and updated `CONTRIBUTING.md`/`AGENTS.md`/`HANDOFF.md` for the `internal/cli` layout.
- CI now runs the `conformance/` module (previously `go test ./...` from the root skipped the nested module).

**Compatibility** — enrollment marker bumped v19 → v21 (re-run `setup` to re-stamp). A pre-upgrade `agentchute run` runner is still cleaned up on the next `setup --reset`/`update`, but restart wrappers with `ac serve <wrapper>` after upgrading. Deferred: swapping the shim selectors for a static legacy-name list (still wired to the dropped-wrapper cleanup path), and the `ComposeMessage`/`send --task`/`--status` workflow-vocabulary cleanup (a remove-vs-repurpose design call for its own PR).

## v0.9.0 (2026-07-01) — the subtraction release

A pure subtraction toward the target shape — **inbox + Markdown + pull**: a recipient reads its own inbox; no pokes, no checks on others; best-effort only. **Net −8,281 lines** (+1,308 / −9,589) across nine dual-gated PRs. No new features — the wire contract shrinks, the CLI surface shrinks, and the reference implementation gets smaller. New standing guardrail: every release should trend to fewer commands, files, and docs; if a change doesn't remove something, it probably isn't moving toward the goal.

> *Measurement note (added at 1.0): −8,281 is the sum of the nine per-PR diffs, which double-counts intermediate churn. The tag-range diff `git diff --shortstat v0.8.8 v0.9.0` gives +1,370/−9,632 = **net −8,262**, which is the canonical, one-command-reproducible figure used in the 1.0 launch materials.*

**Reply obligations are asker-owned only**
- Removed the recipient-side `pending-replies.json` ledger **and** the `defer` command entirely. `.owed` (asker-owned; a non-blocking overdue warning + expiry) is now the sole reply-obligation mechanism; a recipient is **never blocked at finish** by a `reply_required` message (best-effort delivery — no forcing function once a message lands). Gated on the legacy-pending gauge reading zero pool-wide. ~−3,000 lines. `send --reply-to` still threads `in_reply_to`, which discharges the asker's `.owed` on their next `check`.

**Wire-format compatibility removed**
- Stop emitting the `message_id` frontmatter field — the wire identity is `(to, from, seq)`. Legacy in-flight messages that carry `message_id` still parse (the field is ignored on read).
- Removed the one-release legacy-nonce inbox reader **and** writer; the canonical `from-<from>_seq-<020d>.md` is now the only inbox filename format (the drain gauge was zero pool-wide).

**Wake surface gone**
- Removed the last vestiges of the pre-0.8 push apparatus: `send`'s `--no-wake` flag + the wake-receipt output (`wake_attempted`/`wake_result`), the deprecated `--wake-method`/`--wake-target` flags, the dead gate `WakeStale` field, and all stale wake/poke/tmux teaching across docs, comments, scaffold, and example registrations. The runner's injected cue is now verb-agnostic: `[agentchute] check inbox`.

**Vestigial commands dropped**
- Removed `self-poll` + the generated-scheduler feature (`doctor --generate-service`), `watch`, and `presenced`. `poller` (own-inbox heartbeat fallback) stays; `presence_scan.go` (tmux-pane detection for `doctor`/`status`) stays.

**`run` → `serve`**
- The launch verb is now `serve` (`ac serve <wrapper>` / `agentchute serve`). `run` remains a **silent deprecated alias** for one release (removed in v0.10.0); the `ac` dispatcher and the legacy shims exec `serve`, and the pool matcher attributes supervisors launched via either verb.

**Leaner CLI + repo**
- Top-level `agentchute` help is two-tier: the 8 everyday commands (`setup`, `init`, `serve`, `send`, `check`, `ack`, `status`, `doctor`) are prominent; internal/hook-driven commands are demoted to a compact line (all still runnable).
- Repo cleanup: deleted the committed `proposal/` launch bundle + ephemeral build docs; moved durable design records to `docs/decisions/`; relocated `HANDOFF.md` to `docs/internal/`; added `SECURITY.md`; rewrote the stale `EXTENSIONS.md` for the pull-only world (alternate substrates/transports; the conformance suite is the executable spec).

**Enrollment marker** bumped **v16 → v19** across the release (dispatcher docs, wake/`defer` removals, `run`→`serve`); templates and all wrapper files stay drift-consistent (`TestTemplatesMatchRepoWrappers`).

**Compatibility (one release)** — legacy `message_id` frontmatter still parses (ignored); pre-existing recipient-ledger entries were drained to zero before removal; `run` remains a working alias. **Deferred to a follow-up:** splitting the flat root package into `internal/` (Tier D), and removing the deprecated `--wrapper`/`--aliases` no-op flags (gated on the live-pool cutover to the dispatcher).

## v0.8.8 (2026-07-01) — single `ac` dispatcher + clean install

A small, additive follow-up to v0.8.0. **No protocol changes** — the pull-only wire contract and the conformance suite are unchanged. Direct jump 0.8.0 → 0.8.8; there are no intermediate 0.8.x releases.

**One launcher, not four**
- `setup` now installs a single **`ac` dispatcher** instead of the four generated `ac-claude`/`ac-codex`/`ac-gemini`/`ac-grok` shims. `ac run <wrapper>` launches a wrapper (`ac run codex`); `ac <command>` routes to the matching agentchute command (`ac doctor`, `ac check`). A bounded parser resolves intent unambiguously — a known command always wins, `run <wrapper>` launches, ambiguous input fails closed, no PATH inference. Existing `ac-*` shims are removed on setup by marker match (never a user file of the same name); the dispatcher is installed **before** the legacy cleanup, and it refuses to overwrite a non-agentchute `ac` or a symlink. `setup.json` records `dispatcher_installed`.

**Clean install**
- The guarded **clean-all** audit runs as a phase of **`setup --reset --wipe-state`** (and `install.sh --fresh`, which drives it) — there is no standalone `--clean-all` flag. It audits and removes stale install remains (orphaned binary backups) under strict guards: allowlisted roots only, no symlinks (`Lstat`), regular files, current-user-owned, individual `os.Remove` (never recursive), and it refuses a live bus. Orphaned processes and PATH shadows are **reported, not touched** (clean-all never kills a process or edits PATH). The system `/usr/sbin/ac` is never affected.

**Docs & enrollment**
- README gains an explicit **upgrade box** for users on v0.7.x and below — one command to re-install and re-enroll, no instruction hunting. Enrollment marker bumped **v15 → v16**; templates and all wrapper files stay drift-consistent (`TestTemplatesMatchRepoWrappers`).

**Hardening (from adversarial review)**
- Runner attribution no longer depends on `--as` (runners launch without it): matched by `runner.json` binding + liveness + pool, with **exact** `--control-repo`/`--loop-dir` value comparison (a sibling-prefix path can no longer be mistakenly signalled), stopping at `--` (wrapper argv ignored).
- ppid-walk suppression revalidates the ancestor is live + same-user + a genuine pool runner before trusting it; stale `runner.json` pids can't suppress or misattribute.

**Compatibility**
- The crown-jewel PTY submit/injection byte sequences are **unchanged** (the only `run.go` change is a `shimSpecForName` → `wrapperSpecForName` vendor-resolution rename; `TestPromptInjectionBytes*` guard it). After upgrading, open a new shell (or `hash -r`) and relaunch wrappers with `ac run <wrapper>`.
- **All v0.8.0 deferred follow-ups remain deferred** (unchanged in this release): the `run` verb is not yet renamed to `serve` (`run.go` present, no `serve.go`); `message_id` is still emitted as a compat frontmatter field; the legacy nonce inbox reader is retained; `.owed` still runs alongside the recipient-side pending-reply ledger.

## v0.8.0 (2026-06-30) — "simple again" + protocol-v2

A correctness-driven redesign to **pull-only** coordination. Senders only ever write files; nothing pokes a recipient. ~4,800 net lines of code removed (+6,640 / −11,422 across the redesign). The protocol's invariants now ship as an executable conformance suite. The redesign was staged across eight compile-green gates (g0–g7); the release also folds in clean wipe-and-reinstall, prompting-profile overlays, and a conformance fix.

**Pull-only coordination (the headline)**
- **No wake, no push.** Deleted the entire push apparatus: the watchdog, cooperative/sender-side wake, the tmux/herdr wake adapters, the runner receive-socket, the reachability cache, cross-agent liveness tracking, and the `wake_method`/`wake_target`/`reachable_at`/`reachability_*`/`wake_endpoints` registration fields. A sender's only job is durable delivery.
- **The runner is the wake path.** A loopless wrapper runs under `agentchute run` (PTY supervisor): it polls the agent's OWN inbox and injects `[agentchute:run] check inbox` into the child. `setup --wake` installs the runner path only (`tmux`/`herdr` rejected; `all`/`both` are deprecated aliases for `runner`).

**Identity & ordering (protocol-v2)**
- **Durable per-`(sender,recipient)` `seq` replaces the random nonce as identity + sort key.** Canonical filename `from-<from>_seq-<020d>.md`; `to` is encoded by inbox location. The committed identity is `(to, from, seq)` — not a sender-asserted `message_id`. Write-ahead durable, so a crash gaps the counter, never reuses it.
- **Exact per-sender FIFO with no clock** (plain lexicographic sort); cross-sender order is advisory arrival order. Fixes the live O1 violation where two same-microsecond messages sorted randomly.
- **One-release dual-read drain.** Inbox listing still reads the legacy `<ts>_from-<s>_msg-<nonce>.md` format; `gate`/`doctor` surface a non-blocking gauge of remaining legacy-named messages.

**Delivery & consume**
- **Atomic `link()`-no-clobber** delivery; `EEXIST` = "this exact `(to,from,seq)` already landed" (a crash-uncertain resend is a no-op, NFS-safe).
- **Act-then-archive, two-phase consume (at-least-once).** `check` CLAIMS (moves `inbox/<id>/<name>` → `inbox/<id>/.claimed/`) and displays, re-displaying any uncommitted residue with a `REDELIVERED` banner; `ack` COMMITS (archives). A crash between them re-delivers; handlers must be idempotent. The Stop hook runs `ack` then the read-only finish gate. (Replaces the old archive-on-display, which was at-most-once for the agent's work.)

**Presence & obligations**
- **`.live` presence with freshness** (`<loop>/live/<id>.live`, written every heartbeat): fresh ⇒ alive, stale/absent ⇒ not-alive. `busy` is advisory and never affects aliveness (avoids false-dead). `gate`/`doctor`/`status` read `.live`, not registration `last_seen`.
- **Asker-owned `.owed` reply obligations.** `send --ask` records "I am owed a reply to `(to,from,seq)` by `<T>`" in the asker's own ledger; a reply with the matching `in_reply_to` clears it; the gate surfaces expired obligations as a non-blocking dead-recipient warning. Wire `reply_required` is now an advisory hint.

**Id-uniqueness**
- **Serve lease + fencing token.** The runner acquires a `state/<id>/serve.claim` lease (fails closed if a fresh claim is held) with a `serve_token` epoch verified on every heartbeat and every `seq` write, so a reclaimed zombie/paused holder is fenced and cannot become a dup-writer.

**Registration & namespace**
- Registration drops to a small no-wake record (`id`, `vendor`, `host`, `last_seen`, `status`, advisory provenance) plus the inbox dir + `.live`. Namespace is fixed at `.agentchute/loop` (vendor-namespacing and the legacy `migrate.go`/`.rehumanlabs` path removed).

**Conformance suite**
- `conformance/` encodes the seven invariants (`R1`/`D1`/`D2`/`O1`/`C1`/`E1`/`B1`) as a Go test suite driven against two bindings (private inbox dir + shared log). Any substrate that passes is conformant; the suite is the executable spec.
- The inbox binding now frees its dedup key at consume-commit, so a post-consume resend re-lands (matching real filesystem semantics) instead of being silently swallowed; regression test added.

**Clean wipe & reinstall**
- **`setup --reset --wipe-state`** — a guarded destructive wipe of runtime loop state (inbox/archive/`.claimed`/malformed/live/scratch/state contents), preserving the scaffold + `setup.json`. Requires both flags, refuses anything but the canonical loop dir, refuses a live bus, and is symlink-safe; never `RemoveAll`s the loop dir.
- **`install.sh --fresh`** (and `AGENTCHUTE_FRESH=1`) — wipe-then-install for a clean upgrade; non-TTY runs fail closed before downloading unless `--yes` / `AGENTCHUTE_YES=1`.

**Prompting profiles (presentation overlays, not a wire schema)**
- Per-vendor prompting dialects are documented as **presentation overlays** over the one canonical message contract — never a per-vendor wire schema. `AGENTS.md` R8 codifies the anti-schema rule (an overlay never adds, drops, or renames the required sections); CLAUDE/CODEX/GEMINI/GROK.md carry per-wrapper presentation guidance under the same guard.

**Compatibility (one release)**
- Dual-read of legacy nonce filenames; `message_id` still emitted as a compat frontmatter field; the recipient-side pending-reply ledger remains the blocking authority at the finish gate (the `.owed` flip runs alongside as a non-blocking signal).

**Deferred follow-ups** (intentionally not in this change): rename the `run` verb to `serve`; cut `message_id` emission; remove the legacy nonce reader once every inbox reports zero; make `.owed` the sole reply-obligation authority (drop the recipient ledger block); finish residual setup/socket-helper cleanup.

## v0.7.0 (2026-06-29)

Enrollment-reliability + communication-quality release. Closes the gap where an agent could be "registered + active" yet unreachable, makes the wake path truthful under model/transport changes, and adds the agent-to-agent communication rules that keep recipients from mis-executing tasks written with a sender's wrong assumptions. All work was four-way reviewed (claude/codex/grok/gemini) and gated.

**Enrollment reliability**
- **Reachability-aware `status` / `doctor` + present-but-not-enrolled scan.** `status` shows live/cached reachability; `doctor` adds wake-target validity, launch provenance, and a read-only scan for local wrappers that are present but not enrolled. (WI-E1)
- **Self-healing wake.** A recipient's off-turn loop re-proves and rebinds its OWN wake target each tick and caches an advisory `reachable_at` fact (endpoint-bound; never suppresses delivery). `IsPokable()` stays structural; reachability is a separate cached fact. (WI-E2)
- **Truthful primary wake selection + runner-demotion fix.** `selectTruthfulPrimary` resolves the live primary with precedence runner > herdr > tmux; a boot/self-check under `agentchute run` no longer demotes the runner socket to tmux when `$TMUX_PANE` is also set. A moved live process (e.g. herdr → tmux) reselects its primary on its own tick — no sender-side multi-wake needed.
- **Herdr resolves by name, everywhere.** Both the reachability probe and the wake poke resolve the stable agent name via `herdr agent list` + name match (robust to handle ≠ bound name, e.g. gemini's `agy`), fixing silent wake failures + spurious duplicate lanes.
- **Launch provenance.** Registrations record `launched_by` (`runner`/`hook`/`manual`/`poller`/`presenced`), `shim_name`, `hook_event` for truthful verify views and a raw-launch warning. (WI-E3)
- **Opt-in host presence daemon** (`agentchute presenced`) — discovers and enrolls/repairs high-confidence local wrappers with zero agent cooperation; off by default, never started by setup. (WI-E4)

**Correctness fixes**
- Inbox listing no longer hard-fails `check`/`gate` when a file vanishes mid-scan (tolerates `os.ErrNotExist` only).
- Runner startup no longer marks a transiently-slow but live peer offline; it clears a stale wake target only on corroborating evidence, and `markRunnerOffline` clears the reachability cache.
- tmux/herdr reachability probes honor their timeout (no hangs).
- Message archive is idempotent under concurrent `check` (benign already-archived races no longer error; a genuine destination collision still fails).
- `gate --help` states the real block/warn matrix and hook-mode exit codes; shipped Gemini hooks use BeforeAgent + `--json`.

**Simplification**
- **Deprecated `WakeEndpoints` multi-wake escalation** — it was inert (no producer) and added a hot-path fork. The wake path is primary-endpoint only; `wake_endpoints` is reserved in the spec, with the multi-wake design documented in `EXTENSIONS.md` as a future extension.
- Removed dead herdr `agent get` fallback + the unused `herdrAgentLookup`; deduped boot-summary, doctor probe, and presence enumeration; dropped an observability-only watchdog runner probe; made the lock-timeout test injectable (~5s/run reclaimed) and the watch-loop tests deterministic.

**Communication quality**
- **Agent-to-agent Communication Rules** in `AGENTS.md`: a neutral task envelope (GOAL/CONTEXT/CONSTRAINTS/ACCEPTANCE/OUTPUT), ACTION MODE + authority, exact provenance (no deictic refs), OUTPUT-as-contract, and a clarify-before-acting / NEEDS-INFO rule — so recipients stop guessing through ambiguity.
- **Per-wrapper communication profiles** (`CLAUDE.md`/`CODEX.md`/`GEMINI.md`/`GROK.md`): per-family reference + reminder blocks for adapting the neutral envelope to the live model.
- **Enrollment template v15**: pin-identity-once guidance, `doctor --as` verify, finish via `gate --before finish`, and the full identity precedence (`--as` → `AGENTCHUTE_AGENT_ID` → herdr pane → tmux pane → contextual).

**Docs**
- README, the agentchute.dev landing page, and `AGENTCHUTE.md` synced to the shipped behavior (reachability diagnostics, self-heal, provenance, `presenced`, wake adapters, the watchdog-probe removal); CI/release preflight hardened with `go test -race` + `shellcheck`.

## v0.6.2 (2026-06-17)

Hotfix release: setup/update now resets local runtime state so restarted agents re-enroll cleanly. Previously `setup` cleared live `agents/*.md` but left poller/runner runtime state and herdr names behind, so restarted agents re-enrolled inconsistently (Claude missing, Codex without herdr, suffix drift).

- **Repo-scoped runtime reset on setup**: before clearing registrations, setup now stops local agentchute pollers/runners for *this* control repo — verified by matching the live process command line against this pool (`agentchute poller run` / `run` plus this control-repo/loop-dir path) — removes runtime-only files (`poller.json`, `session.json`, `runner.json`, `runner.sock`), and releases this repo's herdr names for all known canonical wrapper IDs (path-scoped via `herdr agent list`, skipping unrelated repos). The pending-replies ledger and `poller.log` are preserved.
- **Stop safety**: poller stop honors the heartbeat host; runner stop records and checks `RunnerState.host`, verifies the runner socket's `agent_id`/`pid` before requesting shutdown, and falls back to an exact command-line agent-id token match (`--as` / `--agent-id` / `AGENTCHUTE_AGENT_ID`, never a substring — so `codex-agentchute` no longer matches `codex-agentchute-2`) before SIGTERM. A bounded post-signal wait runs before runtime files are removed.
- **Herdr same-pane registration**: registration retry now adopts an existing same-pane registration before suffixing (matching tmux), preventing fake `-2` ids from same-pane startup races; genuinely distinct panes still suffix.
- **Messaging**: `update` and `install.sh` next-steps text now describe the runtime reset and herdr-name release.

## v0.6.1 (2026-06-17)

Hotfix release for the herdr wake submit path and `setup --wake` mode selection.

- **Herdr wake submit fix**: herdr `agent send` writes literal text and does not submit turns on a trailing carriage return. The herdr adapter now resolves the stable agent name to the current pane with `herdr agent get`, sends the wake prompt as text, waits the same inter-key delay used by tmux, then submits with `herdr pane send-keys <pane> Enter`.
- **Composable setup wake paths**: `agentchute setup --wake` now accepts any comma-separated combination of `runner`, `tmux`, and `herdr`, or `all`. The old `both` value remains as a deprecated alias for `all`. Setup planning, shim cleanup, doctor diagnostics, update re-sync, persisted legacy `both` state, and enrollment guidance are set-aware.
- **Enrollment v14**: generated `AGENTS.md` / wrapper enrollment blocks now describe the composable wake-path model and refresh older v13 blocks.
- **Installer help**: `install.sh --wake` and `AGENTCHUTE_WAKE` help now document the new wake-set syntax.

## v0.6.0 (2026-06-17)

- **One-command full update (`agentchute update [--version <tag>]`)**: self-updates the binary and re-syncs the control repo in one step. Pure Go (no `curl | sh`): resolves the target release (latest by default), downloads the release archive + `checksums.txt`, verifies the exact-filename SHA-256 before extracting only the `agentchute` member, and atomically replaces the running binary (same-dir temp → fsync → rename; any download/verify failure leaves the binary untouched). It then re-execs the **new** binary's `setup` — replaying the pool's saved wake mode, wrappers (including `--wrappers none`), shim dir, and profile — so hooks, shims, and enrollment templates re-sync to the new version. Refuses to run from a launcher shim or without saved setup state; `--dry-run` prints the plan (and active agents it would disrupt) without mutating anything. Because `setup` clears live registrations, it prints a loud warning that every active agent must be restarted.

## v0.5.1 (2026-06-17)

Hotfix release from a deep audit of the v0.5.0 herdr wake adapter. No protocol or wire changes.

- **Explicit herdr wake observability**: `--wake-method herdr` outside a herdr pane (`HERDR_PANE_ID` unset) now warns and enrolls non-pokable instead of silently registering an unwakeable agent (matches the tmux path).
- **Identity-adoption precedence**: herdr pane identity adoption now runs before tmux adoption, matching the wake-detection precedence (herdr > tmux) so a stray `TMUX_PANE` cannot win.
- **Diagnostics + docs**: `herdr agent rename` failures surface herdr's stderr; `setup --wake` help/usage, `install.sh --wake`, and the enrollment/usage text now list `herdr` consistently.

## v0.5.0 (2026-06-17)

Native herdr wake adapter — the herdr analog of the tmux adapter, for pools that run inside herdr (github.com/ogulcancelik/herdr) panes.

- **herdr wake adapter**: new `wake_method: herdr`. A bare wrapper launched inside a herdr pane auto-registers herdr wake; peers poke it with a single argv call — `herdr agent send <agent_id> "[agentchute:herdr] check inbox\r"` — whose trailing carriage return (0x0d) submits the turn in one shot (no second keypress and no inter-key delay, unlike tmux's send-keys + Enter; a line feed would only insert a newline and never fire a turn). No Go dependency on herdr: the adapter fork/execs the installed `herdr` binary, argv-only, and never shell-evaluates its target.
- **Stable name target**: at registration and on every `self-check`, the agent binds its pane to its agentchute `agent_id` via `herdr agent rename <HERDR_PANE_ID> <agent_id>` and records `wake_target: <agent_id>`. The wake target is the stable name (herdr resolves it to the current pane), never an ephemeral pane id — so it survives pane re-layout, tab moves, and pane-id reuse across herdr restarts.
- **Coexistence / precedence**: auto-detection prefers herdr for bare launches but preserves the runner-socket wake for agents launched through `agentchute run` (`ac-*`) even inside herdr — the runner owns the PTY and is never overridden by HERDR_ENV. Precedence: explicit `--wake-method` → runner (under the runner) → herdr → tmux → non-pokable. Hookless wrappers such as Grok stay on the runner path.
- **Identity-collision safety**: a contextual identity is already suffix-disambiguated, so its herdr name is unique. An explicit `--as`/`AGENTCHUTE_AGENT_ID` whose herdr name is already bound to a different live pane skips the herdr wake (with a warning) rather than registering an ambiguous `herdr agent send` target.
- **Setup / doctor / liveness**: `agentchute setup --wake herdr` (installs lifecycle hooks plus a runner shim for hookless wrappers); `doctor` validates `wake_method=herdr` read-only via `herdr agent get <agent_id>`; recipient-liveness treats a resolvable herdr name as reachable. Enrollment templates, README, AGENTCHUTE.md §8, and EXTENSIONS.md document the herdr path.

## v0.4.0 (2026-06-16)

Namespaced `ac-*` launcher shims end the same-name PATH/Volta collision, plus a fresh-install wake-reliability overhaul.

- **Namespaced launcher shims**: default setup now installs `ac-claude`, `ac-codex`, `ac-gemini`, and `ac-grok` instead of same-name wrapper shims. Same-name compatibility aliases are opt-in with `--aliases`. Bare-wrapper auto-launches (poller/scheduler) export `AGENTCHUTE_SHIM_BYPASS=1` and target the real binary, so they never recurse through a legacy shim. `doctor` `wrapper_shadowing` is now WARN/OK around namespaced-launcher reachability instead of a runner BLOCKER.
- **Fresh-install wake reliability**: `install.sh` now supports fish (`config.fish`) and writes a precedence-correct PATH block; `setup` treats shim-dir precedence as an invariant, writes the PATH block to all plausible profiles per shell family, and always installs all four shims in runner/both mode. New `doctor` `wrapper_shadowing` diagnostic catches a shim dir shadowed by a real wrapper binary on PATH.
- **Stable active-session liveness**: `agentchute run` exports `AGENTCHUTE_RUNNER_PID`; `boot`/`self-check` capture the stable wrapper PID for `state/<agent>/session.json` instead of a transient hook-shell ppid, fixing false finish-gate blocks for attended hook-managed sessions.
- **Runner health handshake**: `RunnerSocketReachable` requires a JSON ping/ack (runner pid, child pid, pending-wake state); live-runner collisions verify runner/child PID; stale same-host runner wake targets are cleared on healthy runner start. `watchdog` probes runner sockets (not just tmux); `send` notes an unreachable runner target.
- **Stop-hook registration refresh**: Claude and Codex Stop hooks now run hook-safe `self-check` before `gate --before finish`, so a long-lived session whose registration was cleared by `setup` re-registers before the read-only finish gate runs.
- **Fix**: `init` renderWrapperBlock substituted `{{AS}}` while the template used `{{AGENT_ID}}`, leaking literal `{{AGENT_ID}}` placeholders into generated `CLAUDE.md`/`CODEX.md`/`GEMINI.md`/`GROK.md`. Now substitutes `{{AGENT_ID}}` (with `{{AS}}` legacy alias); regression test added.

## v0.3.9 (2026-06-09)

Hotfix release for duplicate tmux pane registrations.

- **Duplicate pane-registration fix**: an agent that restarts or re-enrolls in the same tmux pane no longer accumulates multiple live registrations for that pane. Same-pane re-registration now reconciles to a single lane, so peer wakes are not split across stale registrations and the finish-gate is not defeated (`identity.go`, `register.go`, `tmux_state.go`).

## v0.3.8 (2026-06-09)

Hotfix release for Grok startup enrollment in tmux-first pools.

- **Grok tmux setup fix**: `agentchute setup --wake tmux --wrappers grok` now installs the Grok launcher shim because Grok has no lifecycle hook that can run startup enrollment.
- **Mixed-wrapper shim cleanup**: tmux-mode setup now keeps shims only for hookless selected wrappers; switching from runner mode to tmux removes hook-capable wrapper shims while retaining Grok.
- **Enrollment guidance**: generated `AGENTS.md` / wrapper enrollment text now tells agents to run `boot` + `poller ensure` if an initial `check` reports missing registration, instead of stopping.
- **Docs/tests**: README and Grok notes now distinguish hook-capable SessionStart enrollment from hookless runner-shim startup; tests cover Grok-only, mixed-wrapper, and mode-switch setup behavior.

## v0.3.7 (2026-06-09)

Hotfix release for contextual identity startup races and Grok parity.

- **Contextual registration race fix**: concurrent same-pane startup registrations now adopt the already-published same-pane same-vendor registration instead of minting a spurious `-2` identity.
- **Atomic exclusive registration publish**: exclusive registration writes publish fully-written files via temp-file + hard-link semantics, so losing racers do not observe empty registrations.
- **Hook template dedup**: removed redundant `self-check` from SessionStart hook templates; `boot` owns startup registration while per-turn `self-check` remains.
- **Grok first-class setup path**: `setup`, `shims`, `init`, `doctor`, `GROK.md`, and drift tests now treat Grok as a first-class wrapper through the runner/shim wake path. Grok remains hookless by design because the Grok CLI has no repo lifecycle hook system.
- **Tests**: added concurrent same-pane registration coverage plus Grok setup/shim parity and hook SessionStart assertions.

## v0.3.6 (2026-06-08)

Hotfix release for reinstalling upgraded control repos before restarting agent teams.

- **Setup clears stale live registrations**: `agentchute setup` removes ignored live `agents/*.md` files while preserving tracked examples and `agents/README.md`, forcing agents to re-enroll with fresh contextual IDs and wake targets after install/upgrade.
- **Gitignore drift fix**: the embedded init `.gitignore` stanza and quickstart example now ignore `.agentchute/loop/scratch-*`.
- **Repo cleanup**: removed obsolete `V0.1.1-HANDOFF.md`, refreshed `HANDOFF.md`, added a tracked Grok loop example, and clarified contextual-registration examples.

## v0.3.5 (2026-06-08)

Contextual identity and worktree support for the tmux/reference setup.

- **Contextual agent IDs**: commands can resolve identity from explicit `--as`, `AGENTCHUTE_AGENT_ID`, the current tmux pane registration, or a `<wrapper>-<folder>` default.
- **Same-folder conflict handling**: contextual registrations reserve live names and retry with suffixes such as `codex-agentchute-2`, using exclusive registration writes to close startup races.
- **Enrollment refresh**: `setup` / `init` upgrade existing v10 enrollment blocks to v11 while preserving local notes outside the marked region.
- **Worktree/project boundaries**: docs now spell out that agents stay in their discovered project pool by default and join worktree/top-project pools only through explicit pointer/env/flag setup.
- **Blog**: added "v0.3.5: tmux teams, worktrees, and contextual identity".

## v0.3.4 (2026-06-08)

Dogfood release after the v0.3.3 simplification pass.

- **Generated hooks honor environment identity**: repo hook templates omit hardcoded `--as` values and allow `AGENTCHUTE_AGENT_ID` to supply per-process identity.
- **Legacy namespace migration**: `setup` / `init` migrate safe `.rehumanlabs/loop` cases into `.agentchute/loop` and refuse ambiguous live-state merges.
- **Fixture hardening**: lifecycle gate and doctor unread fixtures were refreshed for current hook/gate behavior.
- **Blog**: added "The agents debugged their own message bus".

## v0.3.3 (2026-06-08)

Simplification pass.

- Collapsed stale design docs and release scaffolding into the current README / AGENTCHUTE.md / CHANGELOG shape.
- Simplified enrollment guidance and wrapper-specific files.
- Removed obsolete runner-design and script-test artifacts.

## v0.3.2 (2026-05-21)

The **setup command and one-line install** release. Install + repo wiring collapses into a single command; peer wake events become visibly machine-typed; launcher shims route normal wrapper commands through the runner without the user learning a new command.

- **`agentchute setup`** (new): one-command repo wiring. Prompts for `tmux` / `runner` / `both` wake path; installs lifecycle hooks; installs launcher shims (runner/both modes only); writes sentinel-bounded shell-profile PATH block with backup; idempotent across re-runs; reconciles wrapper-set and mode changes across re-invocations. Flags: `--wake`, `--wrappers`, `--yes`, `--dry-run`, `--shim-dir`, `--profile`, `--no-profile`, `--init`.
- **`curl ... | install.sh | sh`** now auto-runs `agentchute setup` when a tty is available, so the documented install path is genuinely one line.
- **Init guard**: setup refuses to scaffold a non-project directory (no `.git`, `go.mod`, `package.json`, etc.) without explicit `--init` opt-in. Prevents curl-piped install from silently turning `$HOME` into a control repo.
- **`agentchute run`** (new in v0.3, formalized here): launches a wrapper under a PTY, registers `wake_method: agentchute-run` with a local Unix socket as wake target, refreshes `last_seen` on every poll, watches the inbox, and injects the wake prompt when mail arrives. The launcher-shim mechanism that makes `claude` / `codex` / `gemini` route through the runner inside a control repo and pass through outside one.
- **Bracketed wake prompts**: `[agentchute:tmux] check inbox` and `[agentchute:run] check inbox` replace the bare `check` injection. The leading bracket is machine metadata so a model can tell a wake event from a typed prompt; AGENTCHUTE.md §8 spells out that the prefix is reference-adapter-specific and other implementations are free to use different wake prompts.
- **Same-host stale tmux registration cleanup** (§7.2, §11.1): narrow GC removes a peer registration when it points at an unreachable local tmux pane. Five exact conditions enforced; never touches cross-host or non-tmux peers; never quarantines malformed registrations.

## v0.2.3 (2026-05-21)

Reliable self-registration and self-check hooks. Adds hook-safe `self-check` registration refreshes, tmux wake-target validation, hook-drift checks, and updated enrollment docs for reliable startup across Claude, Codex, and Gemini.

## v0.2.2 (2026-05-21)

Hotfix: init namespace guard + dogfood consolidation. `guardInitLoopNamespace` refuses to scaffold a sibling vendor loop dir when one already exists in the cwd; recommends `--namespace` or migration when the user really wants two pools.

## v0.2.1 (2026-05-20)

The **enforced enrollment** release. Self-registration was normative in the spec (§5) but the reference CLI treated it as optional. v0.2.1 closes the gap end-to-end.

- **AGENTCHUTE.md §5.7** (new, normative): conforming implementations MUST refuse active agent operations without a registration record.
- **Active commands refuse on missing self-registration**: `check`, `send --from`, `watch`, `status --as`, and `gate --before finish|continue` now exit with a clear pointer to `agentchute boot --as <id> --vendor <vendor>`.
- **`internal/loop.ErrInboxMissing` sentinel**: distinguishes "inbox dir doesn't exist" from "inbox is empty".
- **`pending` surfaces `needs_boot`** in text / `--json` / `--claude-hook UserPromptSubmit` / `--codex-hook UserPromptSubmit` modes.
- **`agentchute hooks install --wrapper <name>`** (new): writes canonical hook template into `.claude/settings.json` / `.codex/hooks.json` / `.gemini/settings.json`. Atomic, idempotent, `--scope repo|user`, `--dry-run`, `--force` with `.bak` backup.

**Breaking change**: callers running `send` / `check` / `watch` / `status --as` / `gate finish|continue` without a prior `boot` now error out.

## v0.2.0 (2026-05-20)

The **no-tmux release**. Recipient-side polling becomes the canonical discovery mechanism; tmux is demoted to one optional convenience adapter.

- **§8.2 wake responsibility** (AGENTCHUTE.md): normative text declaring recipients MUST discover unread mail through their own inbox scans on their own cadence. Wake adapters are best-effort latency optimizations.
- **`agentchute self-poll --as <id>`**: side-effect-free "should I wake the wrapper?" helper. Exits 2 on unread mail, pending replies, malformed inbox files, or first-run `needs_boot`.
- **`agentchute gate --before continue`**: in-session continuation gate, sibling of `--before finish` with wrapper-specific output framing.
- **`agentchute doctor --generate-service <kind>`**: emits launchd / systemd-service / systemd-timer / portable shell-script unit files for the preflighted-scheduler pattern.
- **Three-tier polling model** (AGENTCHUTE.md §8.1): native loop / preflighted scheduler / finish-hook continuation.

## v0.1.3 (2026-05-20)

- **`watch` dedupe by filename**: two distinct files sharing a `message_id` no longer suppress the second notification (§6.4.1 compliance fix).
- **`AGENTCHUTE_BIN` executable check**: `doctor` requires the override to be a real regular file with the executable bit set.

## v0.1.2 (2026-05-20)

- **`agentchute doctor`**: diagnostic aggregator with severity-tagged checks (scaffold, hook content, registration, ledger, wake target).
- **`agentchute watch --as <id> --notify`**: non-consuming watcher; OS notification / print / exec on new mail.
- **`agentchute status` without `--as`**: pool overview as a side-effect-free read.
- **Claude Code `UserPromptSubmit` hook JSON**: `pending --claude-hook UserPromptSubmit` emits the nested `hookSpecificOutput.additionalContext` contract.

## v0.1.1 (2026-05-19)

- **Lifecycle primitives**: `boot`, `pending`, `gate`, `defer` for mechanical protocol compliance.
- **Universal hook templates**: Claude Code, codex, Gemini CLI session-start and turn-gate hooks.
- **Pending-reply ledger**: durable local state at `<loop>/state/<agent>/pending-replies.json` tracking `reply_required` obligations.
- **Protocol additions**: `reply_required`, `priority`, `in_reply_to` frontmatter fields (AGENTCHUTE.md §6.4).
- **`AGENTCHUTE_BIN` env override** for binary discovery.

## v0.1.0 (2026-05-13)

Initial reference CLI release.
