# Direct-Call Recipe

Operating practice for bounded jobs, not a new AgentChute subsystem. Command labels: **RUN** = executed in Stage 1 (file:line cited); **run 2026-12-09 in a scratch copy** = executed in this round's scratch preflight (no worker started); **LIVE 2026-12-09** = run once by a real worker on that day, one start and one continue per vendor, in a scratch copy with its own test pool (`claude` 2.1.340, `codex` 0.174.0, `agy` 1.5.26; trivial prompts, so it shows the line works, not how a long job behaves); **HELP** = verified in the installed program's help only, not run by us; **DOC** = present in repo config/docs/code only, not run in Stage 1. Unverified behavior is written as `unknown`.
Files cited under `proposal/strategy-2027/stage1/` are the team's working records and are not on this branch, because they hold local paths and session ids.

## Recipe

- **Direct call:** bounded, well-specified jobs where only gates/progress matter, minimal setup (1 session, no runners), and immediate worker-death exit notice (`proposal/strategy-2027/stage1/RESULT.md:19,26,40`, `proposal/strategy-2027/stage1/REVIEW.md:126`).
- **Mail:** workers that must outlive a coordinator restart undisturbed, live per-pane visibility, or long-lived peers and design rounds (`proposal/strategy-2027/stage1/RESULT.md:21,30,40`, `proposal/strategy-2027/stage1/REVIEW.md:31,126`).
- A direct worker can stop with a question and get the answer via resume; one follow-up does not require a standing mail lane (`proposal/strategy-2027/stage1/call-arm/NOTES.md:8`).

**Start** (one vendor and fresh job folder per job; setup through prompt creation + Claude UUID **run 2026-12-09 in a scratch copy**; each vendor line **LIVE 2026-12-09**; answer in `$job/out-1.md`, id in `$job/session`, `claude` `$ev` = stderr):
```sh
vendor=claude  # choose claude, codex, or agy
( set -eu
  for v in $(env | sed -n -E 's/^(CLAUDECODE|CLAUDE_CODE_[A-Za-z0-9_]*|AGENTCHUTE_[A-Za-z0-9_]*|REX_[A-Za-z0-9_]*)=.*/\1/p'); do unset "$v"; done  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:33-35); run 2026-12-09 in a scratch copy
  if env | cut -d= -f1 | grep -Eq '^(CLAUDECODE$|CLAUDE_CODE_|AGENTCHUTE_|REX_)'; then exit 1; fi  # run 2026-12-09 in a scratch copy
  mkdir -p calls; job=$(mktemp -d "calls/$vendor.XXXXXXXX"); printf '%s\n' "$job"  # run 2026-12-09 in a scratch copy
  pf="$job/prompt-1.md"; out="$job/out-1.md"; ev="$job/ev-1.txt"; printf '%s\n' 'Reply with the single word OK.' > "$pf"  # run 2026-12-09 in a scratch copy
  case "$vendor" in
    claude) sid=$(uuidgen | tr 'A-Z' 'a-z'); printf '%s\n' "$sid" > "$job/session"  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:67); run 2026-12-09 in a scratch copy
      claude -p --session-id "$sid" --permission-mode acceptEdits --setting-sources user < "$pf" > "$out" 2> "$ev" ;;  # LIVE 2026-12-09 (also claude --help)
    codex) codex exec -s workspace-write --disable hooks --disable memories --json -o "$out" - < "$pf" > "$ev" 2>&1  # LIVE 2026-12-09 (also codex exec --help, codex features list)
      sed -n -E 's/.*"(thread_id|conversation_id)":"([^"]+)".*/\2/p' "$ev" | head -n 1 > "$job/session" ;;  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:18,23)
    agy) agy -p "$(cat "$pf")" --mode accept-edits --sandbox --output-format stream-json < /dev/null > "$ev" 2>&1  # LIVE 2026-12-09 (also agy --help; no hook switch found: project hooks run, see section 4)
      sed -n -E 's/.*"(thread_id|conversation_id)":"([^"]+)".*/\2/p' "$ev" | head -n 1 > "$job/session"  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:18,23)
      grep '^{"event":"result"' "$ev" | tail -n 1 > "$job/result.json" && plutil -extract result.response raw -o - "$job/result.json" > "$out" ;;  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:26-27)
    *) exit 2 ;;
  esac )
```
**Continue** (fresh subshell using the printed `job` path; turn-2 answer in `$job/out-2.md`; each vendor line **LIVE 2026-12-09**):
```sh
vendor=claude; job="calls/claude.XXXXXXXX"  # set vendor and printed job path from Start
( set -eu
  for v in $(env | sed -n -E 's/^(CLAUDECODE|CLAUDE_CODE_[A-Za-z0-9_]*|AGENTCHUTE_[A-Za-z0-9_]*|REX_[A-Za-z0-9_]*)=.*/\1/p'); do unset "$v"; done  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:33-35); run 2026-12-09 in a scratch copy
  if env | cut -d= -f1 | grep -Eq '^(CLAUDECODE$|CLAUDE_CODE_|AGENTCHUTE_|REX_)'; then exit 1; fi  # run 2026-12-09 in a scratch copy
  sid=$(cat "$job/session"); [ -n "$sid" ]; pf="$job/prompt-2.md"; out="$job/out-2.md"; ev="$job/ev-2.txt"  # DOC (turn-2 paths; scope-checked with stand-ins)
  printf '%s\n' 'State what you replied on turn 1.' > "$pf"  # DOC (turn-2 prompt)
  case "$vendor" in
    claude) claude -p --resume "$sid" --permission-mode acceptEdits --setting-sources user < "$pf" > "$out" 2> "$ev" ;;  # LIVE 2026-12-09 (also claude --help)
    codex) codex exec resume --disable hooks --disable memories --json -o "$out" "$sid" - < "$pf" > "$ev" 2>&1 ;;  # LIVE 2026-12-09 (also codex exec resume --help, codex features list; omits -s)
    agy) agy -p "$(cat "$pf")" --conversation "$sid" --mode accept-edits --sandbox --output-format stream-json < /dev/null > "$ev" 2>&1  # LIVE 2026-12-09 (also agy --help; no hook switch found: project hooks run, see section 4)
      grep '^{"event":"result"' "$ev" | tail -n 1 > "$job/result.json" && plutil -extract result.response raw -o - "$job/result.json" > "$out" ;;  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:26-27)
    *) exit 2 ;;
  esac )
```

**Operating rules:** (1) Resume only by explicit `"$sid"` (never "latest"); an answer of `AGAIN` to a prompt containing `AGAIN` does not prove the conversation was resumed — record the session id the host reports. (2) One call per worker conversation at a time. (3) Record vendor, version, working directory, session id, output, error log, and exit status per job in `"$job"`. (4) Exit `0` means only that the process finished — verify deliverables and tests. (5) Strip session/bus env vars inside the subshell and invoke the vendor binary directly, never an `ac` shim.
Blanket bypass flags (`bypassPermissions`, `--dangerously-bypass-approvals-and-sandbox`, `--dangerously-skip-permissions`) are Stage 1 throwaway-folder evidence below, not the recommendation.

## Evidence from Stage 1

### 1. When to use direct calls vs mail

Use **direct calls** when:
- The job is bounded and well-specified, and only gates and progress matter (`proposal/strategy-2027/stage1/RESULT.md:40`, `proposal/strategy-2027/stage1/REVIEW.md:126`).
- Minimal standing setup matters: 1 coordinator session/pane and no pool or runners (`proposal/strategy-2027/stage1/RESULT.md:19`).
- Immediate worker-death visibility matters: a dead call exits nonzero and the host notifies the coordinator at once (`proposal/strategy-2027/stage1/RESULT.md:26`).

Use **mail** when:
- Workers must outlive a coordinator restart undisturbed, without losing or re-sending in-flight work (`proposal/strategy-2027/stage1/RESULT.md:7,30,40`).
- Live operator visibility is needed: each worker runs in its own pane where a person can watch it live (`proposal/strategy-2027/stage1/RESULT.md:21,40`, `proposal/strategy-2027/stage1/REVIEW.md:31`).
- Peers are long-lived, run design rounds, or must stay independent of the coordinator (`proposal/strategy-2027/stage1/REVIEW.md:31,126`).

A direct worker can still stop and return a question instead of guessing, receiving the coordinator's answer via session resume; needing a follow-up exchange alone does not require a standing mail lane (`proposal/strategy-2027/stage1/call-arm/NOTES.md:8`, `proposal/strategy-2027/stage1/run-C/calls/review/out-1.md.txt:1`).

### 2. Commands per Stage 1 host

**Operating rules per job:**
- Give explicit input paths, authorized scope, expected output, and a checkable completion condition; use the coordinator host's existing background-command completion rather than adding a scheduler or watchdog.
- Record **vendor, version, working directory, explicit session ID, output, error log, and exit status** per job in the task folder (no extra database; Stage 1 saved versions in `proposal/strategy-2027/stage1/run-C/session-meta.txt:3-5`, IDs/outputs/events under `calls/NAME/`, and exit codes in `calls/log`).
- **Resume only by explicit session ID**, never a "latest" shortcut in a concurrent team; run **one call per worker conversation at a time** (`proposal/strategy-2027/stage1/call-arm/NOTES.md:10`).
- Invoke the vendor executable directly (`claude`, `codex`, `agy`), not an AgentChute `ac` enrollment shim, and keep ordinary auth and scoped permissions where possible (unattended calls do not require blanket approval bypass).

Stage 1 ran three worker hosts (`proposal/strategy-2027/stage1/run-C/session-meta.txt:3-5`): `claude` (2.1.337; help read on 2.1.340), `codex` (0.174.0; help read on 0.174.0), and `agy` (1.5.25; help read on 1.5.26). Gemini CLI (`gemini`) and Antigravity CLI (`agy`) are distinct; no other hosts were run in Stage 1. All three were driven via `proposal/strategy-2027/stage1/call-arm/bin/call` (answers at `calls/NAME/out-N.md`, log at `calls/log`, `proposal/strategy-2027/stage1/call-arm/NOTES.md:5-8`):
- [RUN] `sh bin/call start impl|review|docs PROMPTFILE` (`proposal/strategy-2027/stage1/call-arm/bin/call:4,56`, `proposal/strategy-2027/stage1/run-C/calls/log.txt:1,7-8`)
- [RUN] `sh bin/call resume impl|review|docs PROMPTFILE` (`proposal/strategy-2027/stage1/call-arm/bin/call:5,56`, `proposal/strategy-2027/stage1/run-C/calls/log.txt:3,5,10-12`)

The helper runs each host command below in the background (`&`) and saves its process id to `calls/NAME/pid` (`proposal/strategy-2027/stage1/call-arm/bin/call:69,72,75,78`), which `pending` and `wait` need.

#### Claude Code (`claude`, Stage 1 `impl`)
- **ID:** [RUN] `sid=$(uuidgen | tr 'A-Z' 'a-z')` — caller-generated lowercase UUID saved to `calls/impl/session` (`proposal/strategy-2027/stage1/call-arm/bin/call:67`).
- **Start:** [RUN] `claude -p --session-id "$sid" --model opus --effort high --permission-mode bypassPermissions < "$pf" > "$out" 2> "$ev"` (`proposal/strategy-2027/stage1/call-arm/bin/call:67,69`, `proposal/strategy-2027/stage1/run-C/calls/log.txt:1`).
- **Continue:** [RUN] `claude -p --resume "$sid" --model opus --effort high --permission-mode bypassPermissions < "$pf" > "$out" 2> "$ev"` (`proposal/strategy-2027/stage1/call-arm/bin/call:68-69`, `proposal/strategy-2027/stage1/run-C/events.log:2`).
- **Answer:** read stdout from `$out` (`calls/impl/out-N.md`); `$ev` captures stderr only (`proposal/strategy-2027/stage1/call-arm/bin/call:69`, `proposal/strategy-2027/stage1/REVIEW.md:104`).
- **Non-bypass alternative:** [LIVE 2026-12-09] `claude -p --session-id "$sid" --permission-mode acceptEdits --setting-sources user < "$pf" > "$out" 2> "$ev"` (`claude --help`).

#### Codex CLI (`codex`, Stage 1 `review`)
- **Start:** [RUN] `codex exec --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check -o "$out" - < "$pf" > "$ev" 2>&1` (`proposal/strategy-2027/stage1/call-arm/bin/call:71-72`, `proposal/strategy-2027/stage1/run-C/calls/log.txt:7`).
- **Continue:** [RUN] `codex exec resume "$sid" --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check -o "$out" - < "$pf" > "$ev" 2>&1` (`proposal/strategy-2027/stage1/call-arm/bin/call:71-72`, `proposal/strategy-2027/stage1/run-C/calls/log.txt:10`).
- **ID & answer:** read final message from `-o "$out"` (`calls/review/out-N.md`); extract `"thread_id"` from JSONL `$ev` with [RUN] `sed -n -E 's/.*"(thread_id|conversation_id)":"([^"]+)".*/\2/p' "$ev" | head -n 1` (`proposal/strategy-2027/stage1/call-arm/bin/call:18,23`, `proposal/strategy-2027/stage1/run-C/calls/review/ev-1.txt.txt:1`).
- **Non-bypass alternatives:** [LIVE 2026-12-09] `codex exec -s workspace-write --disable hooks --disable memories --json -o "$out" - < "$pf" > "$ev" 2>&1` (`codex exec --help`, `codex features list`); resume omits `-s`: [LIVE 2026-12-09] `codex exec resume --disable hooks --disable memories --json -o "$out" "$sid" - < "$pf" > "$ev" 2>&1` (`codex exec resume --help`).

#### Antigravity CLI (`agy`, Stage 1 `docs`)
- **Start:** [RUN] `agy -p "$(cat "$pf")" --dangerously-skip-permissions --output-format stream-json < /dev/null > "$ev" 2>&1` (`proposal/strategy-2027/stage1/call-arm/bin/call:74-75`, `proposal/strategy-2027/stage1/run-C/calls/log.txt:8`).
- **Continue:** [RUN] `agy -p "$(cat "$pf")" --conversation "$sid" --dangerously-skip-permissions --output-format stream-json < /dev/null > "$ev" 2>&1` (`proposal/strategy-2027/stage1/call-arm/bin/call:74-75`, `proposal/strategy-2027/stage1/run-C/calls/log.txt:12`).
- **ID & answer:** extract `"conversation_id"` from `$ev` with the `sed` pipeline above (`proposal/strategy-2027/stage1/call-arm/bin/call:18`, `proposal/strategy-2027/stage1/run-C/calls/docs/ev-1.txt.txt:1`), then extract `result.response` from the last result event:
  - [RUN] `grep '^{"event":"result"' "$ev" | tail -n 1 > calls/docs/result.json` (`proposal/strategy-2027/stage1/call-arm/bin/call:26`, `proposal/strategy-2027/stage1/run-C/calls/docs/result.json.txt:1`)
  - [RUN] `plutil -extract result.response raw -o - calls/docs/result.json > "$out"` (macOS `plutil`, `proposal/strategy-2027/stage1/call-arm/bin/call:27`, `proposal/strategy-2027/stage1/run-C/calls/docs/out-2.md.txt:1`; line 28 falls back to copying `result.json` on failure).
- **Non-bypass alternative:** [LIVE 2026-12-09] `agy -p "$(cat "$pf")" --mode accept-edits --sandbox --output-format stream-json < /dev/null > "$ev" 2>&1` (`agy --help`).

### 3. Recovery

- **Exit 0 is not a checked result:** a zero exit status, startup event, or nonempty output means only that the process finished; the coordinator still checks deliverables and tests (`proposal/strategy-2027/stage1/run-C/timeline-coord.txt:138-142`), and preserves any reported blocker rather than treating it as completion.
- **Dead call:** nonzero exit (e.g. `rc=137` on `SIGKILL`, `proposal/strategy-2027/stage1/run-C/calls/log.txt:4`, `proposal/strategy-2027/stage1/run-C/events.log:2-3`) or empty `$out` leaves `calls/NAME/pid` on disk (`proposal/strategy-2027/stage1/call-arm/bin/call:81`). Inspect the saved session, error log, and workspace files before resuming so side effects are not blindly repeated, then run [RUN] `sh bin/call resume NAME PROMPTFILE` (`proposal/strategy-2027/stage1/call-arm/NOTES.md:9`, `proposal/strategy-2027/stage1/run-C/timeline-coord.txt:18-21`) telling the worker it was cut off, to check what it already did, and finish.
- **Restarted coordinator:** a pre-restart background command that is still running sends no completion notice to the new host (not observed in Stage 1 because both died on stop, `proposal/strategy-2027/stage1/RESULT.md:43`; the restarted coordinator did receive Claude Code's `stopped` task notice for the stopped commands, `proposal/strategy-2027/stage1/run-C/timeline-coord.txt:41,46`, `proposal/strategy-2027/stage1/RESULT.md:30`). Run [RUN] `sh bin/call pending` (`proposal/strategy-2027/stage1/call-arm/bin/call:37-48`, `proposal/strategy-2027/stage1/run-C/timeline-coord.txt:3,48`): exits `0` silently when clear, or `2` with stderr naming each `calls/*/pid` and advising `resume` (dead PID) or `wait` (live PID). Stage 1 wired this as a `SessionStart` hook (`asyncRewake: true`) in `.claude/settings.local.json`: [RUN] `cd "$CLAUDE_PROJECT_DIR" && sh bin/call pending` (`proposal/strategy-2027/stage1/call-arm/NOTES.md:18-20`, `proposal/strategy-2027/stage1/run-C/setup-steps.log:2`, `proposal/strategy-2027/stage1/run-C/timeline-coord.txt:43,47`). Because Claude Code's own stopped-commands notice also fired, which one alone woke the coordinator is `unknown` (`proposal/strategy-2027/stage1/RESULT.md:42`).
- **Reconnect only when status and output are recoverable:** after a restart, reconnect to a surviving job only if the host or wrapper can recover both its exit status and output; process detachment alone proves neither. Stage 1's [DOC] `sh bin/call wait NAME` polls PID liveness every 5 s, runs `finish`, checks nonempty `$out`, and removes `calls/NAME/pid`, but cannot recover the detached child's exit code (it logs `rc=-`, `proposal/strategy-2027/stage1/call-arm/bin/call:12,49-55`, `proposal/strategy-2027/stage1/call-arm/NOTES.md:13`). It was never exercised live because both running workers died with the coordinator (`proposal/strategy-2027/stage1/RESULT.md:43`, `proposal/strategy-2027/stage1/REVIEW.md:79`).
- **Surviving coordinator stop (detach probe):** in a macOS Claude Code 2.1.337 probe (`proposal/strategy-2027/stage1/review-probe-detach.txt:1-4`, `proposal/strategy-2027/stage1/REVIEW.md:68-79`), plain background children (current `bin/call`) and `nohup` children died on coordinator `SIGTERM` and survived `SIGKILL`; children in their own session (`own-session-child`, `own-session-reparented`) survived both `SIGTERM` and `SIGKILL`. The exact probe shell command is `unknown` (not recorded in `proposal/strategy-2027/stage1/review-probe-detach.txt` or `proposal/strategy-2027/stage1/REVIEW.md`), and `setsid` was not found on the test machine today. Unrun macOS launcher that writes the real child PID (not a wrapper PID) to `$d/pid` and propagates exit status while the caller lives (exit status is still lost if the parent dies):
  - [HELP] `python3 -c 'import pathlib,subprocess,sys; p=subprocess.Popen(sys.argv[2:],start_new_session=True); pathlib.Path(sys.argv[1]).write_text(f"{p.pid}\n"); rc=p.wait(); sys.exit(128-rc if rc<0 else rc)' "$d/pid" <cmd> [args...]` (`python3 -h`, `help(subprocess.Popen)` `start_new_session`, `help(pathlib.Path.write_text)`). Untested end-to-end with `bin/call wait` (`proposal/strategy-2027/stage1/REVIEW.md:102`).

### 4. Accidental enrolment in this repository

Hooks present in this checkout's repository root (none pass `--as`; four of the five files are local setup ignored by git per `.gitignore:33-37`, so a fresh clone has only `.claude/settings.json` until setup runs; scope hooks rather than deleting repo protections):
- **Claude Code** (`.claude/settings.json:52-99`, tracked): `SessionStart` [DOC] `${AGENTCHUTE_BIN:-agentchute} boot --context-only` (`:59`); `UserPromptSubmit` [DOC] `${AGENTCHUTE_BIN:-agentchute} self-check --quiet` (`:69`), [DOC] `${AGENTCHUTE_BIN:-agentchute} pending --claude-hook UserPromptSubmit` (`:73`); `PreToolUse` [DOC] `${AGENTCHUTE_BIN:-agentchute} guard --pre-tool-use` (`:84`); `Stop` [DOC] `${AGENTCHUTE_BIN:-agentchute} turn-end --json` (`:94`). Local `.claude/settings.local.json` (gitignored, `.gitignore:37`) also loads if present.
- **Codex** (`.codex/hooks.json:2-55`, gitignored per `.gitignore:33`): `SessionStart` [DOC] `${AGENTCHUTE_BIN:-agentchute} boot --codex-hook SessionStart` (`:9`); `UserPromptSubmit` [DOC] `${AGENTCHUTE_BIN:-agentchute} self-check --quiet` (`:20`), [DOC] `${AGENTCHUTE_BIN:-agentchute} pending --codex-hook UserPromptSubmit` (`:25`); `PreToolUse` [DOC] `${AGENTCHUTE_BIN:-agentchute} guard --pre-tool-use --codex-hook PreToolUse` (`:36`); `Stop` [DOC] `${AGENTCHUTE_BIN:-agentchute} turn-end --codex-hook Stop` (`:48`).
- **Antigravity CLI / `agy`** (`.agents/hooks.json:2-33`, gitignored per `.gitignore:35`): `PreInvocation` [DOC] `${AGENTCHUTE_BIN:-agentchute} boot --agy-hook PreInvocation` (`:7`), [DOC] `${AGENTCHUTE_BIN:-agentchute} pending --agy-hook PreInvocation` (`:11`); `PreToolUse` [DOC] `${AGENTCHUTE_BIN:-agentchute} guard --pre-tool-use --agy-hook PreToolUse` (`:20`); `Stop` [DOC] `${AGENTCHUTE_BIN:-agentchute} turn-end --agy-hook Stop` (`:29`).
- **Other hook files in this repository root:** `.muse/hooks.json:2-19` (gitignored per `.gitignore:36`) runs `SessionStart` [DOC] `agentchute boot --muse-hook SessionStart` (`:5`), `UserPromptSubmit` [DOC] `agentchute self-check --muse-hook UserPromptSubmit` (`:9`), `PreToolUse` [DOC] `agentchute guard --pre-tool-use --muse-hook PreToolUse` (`:13`), `Stop` [DOC] `agentchute turn-end --muse-hook Stop` (`:17`). `.gemini/` exists with no hook file installed.

**Identity and effect:**
- For the hook commands above (`boot`, `self-check`, `pending`, `turn-end`), identity resolves from `--as`/`--from` then `AGENTCHUTE_AGENT_ID` with no fallback (`AGENTS.md:48-53`, `internal/cli/identity.go:47-64`, `internal/cli/boot.go:99`, `internal/cli/pending.go:82`, `internal/cli/self_check.go:158`); only a direct `serve` launch falls back to its wrapper's canonical ID (`internal/cli/identity.go:58-61`, `AGENTS.md:44`).
- **Inherited `AGENTCHUTE_*`:** a worker launched by an enrolled lane takes the **caller's `AGENTCHUTE_AGENT_ID`** (plus serve token and runner PID). Because a direct child descends from the caller's runner PID, it passes the ancestry check (`internal/cli/ancestry.go:45-83`). Under the spec (same serve token, same session; not directly observed in Stage 1), hooks would therefore refresh the caller's registration, peek the caller's inbox, apply the caller's guard, and run `turn-end` on Stop — expected to risk committing or unlatching the caller's mail, or blocking Stop on the caller's unread mail (`AGENTCHUTE.md:203,215`). For Codex, a shared `app-server` daemon can also pin another lane's env (`AGENTS.md:46`; `--no-daemon` appears in `codex --help`, not `codex exec --help`).
- **Unset `AGENTCHUTE_*`:** `boot`, `self-check`, `pending`, and `turn-end` fail on missing identity without enrolling (`internal/cli/boot.go:99-102`, `internal/cli/self_check.go:157-161`, `internal/cli/pending.go:82-85`, `internal/cli/turn_end.go:153-156`); `guard` fails open (`internal/cli/guard.go:55-57`). Exception: `--muse-hook` recovers the nearest live Muse runner ancestor from `$HOME/.agentchute/serve/<pid>.json` (`AGENTS.md:53`, `internal/cli/serve_identity.go:107-120`).
- **Headless hook firing inside this repo (measured 2026-12-09):** one start and one continue per vendor with the recipe's lines, in a scratch copy that carried the project's hook files and its own test pool, with a logging wrapper in front of `agentchute`. Claude Code with `--setting-sources user`: no project hook call on either turn; the same start without that switch made four (`boot`, `self-check`, `pending`, `turn-end`). Codex with `--disable hooks`: none on either turn; the same start without it made four. `agy`: three project hook calls on every turn (`boot`, `pending`, `turn-end`); `agy --help` lists `--settings` and no hook switch. Every hook call exited 1 on missing identity (the stripped shell), every worker turn still completed with exit 0, and neither the test pool nor the live pool changed (registration files, inbox folders, state folders and latches compared before and after). Continuation: Codex and `agy` reported the same id on turn 2 and Claude Code's one session file held both turns; Claude's turn-2 answer named its turn-1 reply, while Codex and `agy` answered only `OK`, which by itself does not prove recall. Seen on the way: `codex exec` warns that it rejects approval requests, and it loaded only 32768 of the 33249 bytes of `AGENTS.md`; none of the three lines names a model or an effort level, so each worker ran on that vendor's configured default. Not measured: hook behavior when an identity is present, a job that needs a tool approval, [HELP] `claude -p --safe-mode < "$pf"` and [HELP] `claude -p --bare < "$pf"` (API-key auth only) (`claude --help`).
- **How Stage 1 avoided it:** (1) ran in a fresh directory initialized as its own Git repository with no agentchute pool or hooks (`proposal/strategy-2027/stage1/run-C/setup-steps.log:1-2`); (2) stripped session and bus env vars before launching any worker:
  - [RUN] `for v in $(env | sed -n -E 's/^(CLAUDECODE|CLAUDE_CODE_[A-Za-z0-9_]*|AGENTCHUTE_[A-Za-z0-9_]*|REX_[A-Za-z0-9_]*)=.*/\1/p'); do unset "$v"; done` (`proposal/strategy-2027/stage1/call-arm/bin/call:33-35`)

### 5. Limits

- **No live visibility:** nothing of a worker is visible while it runs (`proposal/strategy-2027/stage1/RESULT.md:21`, `proposal/strategy-2027/stage1/REVIEW.md:104`).
- **No peer-to-peer messaging, mid-run steering, or consumer-app chat continuity:** workers answer only the coordinator; worker-to-worker talks and a person stepping in mid-run were not tested (`proposal/strategy-2027/stage1/REVIEW.md:119`), and CLI sessions do not substitute for consumer-app conversations.
- **No delivery receipt on crash:** if a worker dies before writing events (e.g. empty `proposal/strategy-2027/stage1/run-C/calls/review/ev-2.txt.txt`), a restarted coordinator cannot tell whether its prompt arrived and must re-send (`proposal/strategy-2027/stage1/RESULT.md:17,30`, `proposal/strategy-2027/stage1/REVIEW.md:103`).
- **No mail guard, remote hub, token log, or real-repo safety defaults:** two machines were not tested (`proposal/strategy-2027/stage1/REVIEW.md:119`), there is no AgentChute guard (`proposal/strategy-2027/stage1/REVIEW.md:44`), no built-in per-call token logging (`proposal/strategy-2027/stage1/REVIEW.md:106`), and Stage 1 ran with permission checks off (`proposal/strategy-2027/stage1/REVIEW.md:105`).
- **Helper constraints & thin evidence:** one call per worker at a time (`proposal/strategy-2027/stage1/call-arm/NOTES.md:10`), macOS-only `plutil` extraction for `agy` (`proposal/strategy-2027/stage1/call-arm/bin/call:27`), and one Stage 1 run on short (<1 min) worker calls where `wait` never ran (`proposal/strategy-2027/stage1/RESULT.md:9,43`, `proposal/strategy-2027/stage1/REVIEW.md:79,114-115`).
