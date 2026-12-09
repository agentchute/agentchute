# Direct-Call Recipe

Operating practice for bounded jobs, not a new AgentChute subsystem. Command labels: **RUN** = executed in one trial run (2026-12; inline comments inside the command blocks keep the original unpublished trial-script line references); **run 2026-12-09 in a scratch copy** = executed in this round's scratch preflight (no worker started); **LIVE 2026-12-09** = run by real workers on that day (`claude` 2.1.340, `codex` 0.174.0, `agy` 1.5.26): one start and one continue per vendor with empty model/effort in a scratch copy with its own test pool (trivial prompts), plus two starts per vendor with model and effort set in empty folders outside any git repo (`codex` with `--skip-git-repo-check`); shows the lines run, not quality; **HELP** = verified in the installed program's help only, not run by us; **DOC** = present in repo config/docs/code only, not run in Stage 1. Unverified behavior is written as `unknown`.

## Recipe

- **Direct call:** bounded, well-specified jobs where only gates/progress matter, minimal setup (1 session, no runners), and immediate worker-death exit notice (one trial run, 2026-12).
- **Mail:** workers that must outlive a coordinator restart undisturbed, live per-pane visibility, or long-lived peers and design rounds (one trial run, 2026-12).
- A direct worker can stop with a question and get the answer via resume; one follow-up does not require a standing mail lane (one trial run, 2026-12).

For how to choose model and effort, see [`MODEL-CHOICE.md`](MODEL-CHOICE.md).

**Start** (one vendor and fresh job folder per job; setup through prompt creation + Claude UUID **run 2026-12-09 in a scratch copy**; vendor lines **LIVE 2026-12-09** with model/effort empty and set — outside a git repo, `codex` exits 1 with `"Not inside a trusted directory and --skip-git-repo-check was not specified."` unless you add `--skip-git-repo-check`, per `codex exec --help` and `codex exec resume --help`; answer in `$job/out-1.md`, id in `$job/session`, `claude` `$ev` = stderr):
```sh
vendor=claude; model=; effort=  # choose claude, codex, or agy; empty model/effort uses vendor default
( set -eu
  for v in $(env | sed -n -E 's/^(CLAUDECODE|CLAUDE_CODE_[A-Za-z0-9_]*|AGENTCHUTE_[A-Za-z0-9_]*|REX_[A-Za-z0-9_]*)=.*/\1/p'); do unset "$v"; done  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:33-35); run 2026-12-09 in a scratch copy
  if env | cut -d= -f1 | grep -Eq '^(CLAUDECODE$|CLAUDE_CODE_|AGENTCHUTE_|REX_)'; then exit 1; fi  # run 2026-12-09 in a scratch copy
  mkdir -p calls; job=$(mktemp -d "calls/$vendor.XXXXXXXX"); printf '%s\n' "$job"; printf 'turn=1 vendor=%s model=%s effort=%s\n' "$vendor" "$model" "$effort" > "$job/meta"  # run 2026-12-09 in a scratch copy
  pf="$job/prompt-1.md"; out="$job/out-1.md"; ev="$job/ev-1.txt"; printf '%s\n' 'Reply with the single word OK.' > "$pf"  # run 2026-12-09 in a scratch copy
  case "$vendor" in
    claude) sid=$(uuidgen | tr 'A-Z' 'a-z'); printf '%s\n' "$sid" > "$job/session"  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:67); run 2026-12-09 in a scratch copy
      claude -p --session-id "$sid" ${model:+--model} ${model:+"$model"} ${effort:+--effort} ${effort:+"$effort"} --permission-mode acceptEdits --setting-sources user < "$pf" > "$out" 2> "$ev" ;;  # LIVE 2026-12-09 (empty and with --model/--effort)
    codex) codex exec ${model:+-m} ${model:+"$model"} ${effort:+-c} ${effort:+"model_reasoning_effort=\"$effort\""} -s workspace-write --disable hooks --disable memories --json -o "$out" - < "$pf" > "$ev" 2>&1  # LIVE 2026-12-09 (empty in git repo; with -m/-c outside git repo via --skip-git-repo-check)
      sed -n -E 's/.*"(thread_id|conversation_id)":"([^"]+)".*/\2/p' "$ev" | head -n 1 > "$job/session" ;;  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:18,23)
    agy) agy -p "$(cat "$pf")" ${model:+--model} ${model:+"$model"} ${effort:+--effort} ${effort:+"$effort"} --mode accept-edits --sandbox --output-format stream-json < /dev/null > "$ev" 2>&1  # LIVE 2026-12-09 (empty and with --model/--effort; no hook switch found inside a repo, see section 4)
      sed -n -E 's/.*"(thread_id|conversation_id)":"([^"]+)".*/\2/p' "$ev" | head -n 1 > "$job/session"  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:18,23)
      grep '^{"event":"result"' "$ev" | tail -n 1 > "$job/result.json" && plutil -extract result.response raw -o - "$job/result.json" > "$out" ;;  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:26-27)
    *) exit 2 ;; esac )
```
**Continue** (fresh subshell using the printed `job` path; turn-2 answer in `$job/out-2.md`; vendor lines **LIVE 2026-12-09** with empty model/effort, model/effort flags **HELP** only until first used):
```sh
vendor=claude; model=; effort=; job="calls/claude.XXXXXXXX"  # set vendor, optional model/effort, and printed job path from Start
( set -eu
  for v in $(env | sed -n -E 's/^(CLAUDECODE|CLAUDE_CODE_[A-Za-z0-9_]*|AGENTCHUTE_[A-Za-z0-9_]*|REX_[A-Za-z0-9_]*)=.*/\1/p'); do unset "$v"; done  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:33-35); run 2026-12-09 in a scratch copy
  if env | cut -d= -f1 | grep -Eq '^(CLAUDECODE$|CLAUDE_CODE_|AGENTCHUTE_|REX_)'; then exit 1; fi  # run 2026-12-09 in a scratch copy
  sid=$(cat "$job/session"); [ -n "$sid" ]; pf="$job/prompt-2.md"; out="$job/out-2.md"; ev="$job/ev-2.txt"  # run 2026-12-09 in a scratch copy
  printf 'turn=2 vendor=%s model=%s effort=%s\n' "$vendor" "$model" "$effort" >> "$job/meta"; printf '%s\n' 'State what you replied on turn 1.' > "$pf"  # run 2026-12-09 in a scratch copy
  case "$vendor" in
    claude) claude -p --resume "$sid" ${model:+--model} ${model:+"$model"} ${effort:+--effort} ${effort:+"$effort"} --permission-mode acceptEdits --setting-sources user < "$pf" > "$out" 2> "$ev" ;;  # LIVE 2026-12-09 (empty); --model/--effort HELP (claude --help)
    codex) codex exec resume ${model:+-m} ${model:+"$model"} ${effort:+-c} ${effort:+"model_reasoning_effort=\"$effort\""} --disable hooks --disable memories --json -o "$out" "$sid" - < "$pf" > "$ev" 2>&1 ;;  # LIVE 2026-12-09 (empty); -m/-c HELP (codex exec resume --help, codex features list; omits -s)
    agy) agy -p "$(cat "$pf")" --conversation "$sid" ${model:+--model} ${model:+"$model"} ${effort:+--effort} ${effort:+"$effort"} --mode accept-edits --sandbox --output-format stream-json < /dev/null > "$ev" 2>&1  # LIVE 2026-12-09 (empty); --model/--effort HELP (agy --help; no hook switch found, see section 4)
      grep '^{"event":"result"' "$ev" | tail -n 1 > "$job/result.json" && plutil -extract result.response raw -o - "$job/result.json" > "$out" ;;  # RUN (proposal/strategy-2027/stage1/call-arm/bin/call:26-27)
    *) exit 2 ;; esac )
```

**Operating rules:** (1) Resume only by explicit `"$sid"` (never "latest"); an answer of `AGAIN` to a prompt containing `AGAIN` does not prove the conversation was resumed — record the session id the host reports. (2) One call per worker conversation at a time. (3) Record vendor, version, model, effort, working directory, session id, output, error log, and exit status per job in `"$job"`. (4) Exit `0` means only that the process finished — verify deliverables and tests. (5) Strip session/bus env vars inside the subshell and invoke the vendor binary directly, never an `ac` shim. (6) The block writes job records under `calls/` in the current folder; to leave a worker folder clean, keep `"$job"` at an absolute path elsewhere and `cd` to the work folder just before the vendor line.
Blanket bypass flags (`bypassPermissions`, `--dangerously-bypass-approvals-and-sandbox`, `--dangerously-skip-permissions`) are Stage 1 throwaway-folder evidence below, not the recommendation.

## Evidence from Stage 1 (one trial run, 2026-12)

### 1. When to use direct calls vs mail

Use **direct calls** when:
- The job is bounded and well-specified, and only gates and progress matter (one trial run, 2026-12).
- Minimal standing setup matters: 1 coordinator session/pane and no pool or runners (one trial run, 2026-12).
- Immediate worker-death visibility matters: a dead call exits nonzero and the host notifies the coordinator at once (one trial run, 2026-12).

Use **mail** when:
- Workers must outlive a coordinator restart undisturbed, without losing or re-sending in-flight work (one trial run, 2026-12).
- Live operator visibility is needed: each worker runs in its own pane where a person can watch it live (one trial run, 2026-12).
- Peers are long-lived, run design rounds, or must stay independent of the coordinator (one trial run, 2026-12).

A direct worker can still stop and return a question instead of guessing, receiving the coordinator's answer via session resume; needing a follow-up exchange alone does not require a standing mail lane (one trial run, 2026-12).

### 2. Commands per Stage 1 host

**Operating rules per job:**
- Give explicit input paths, authorized scope, expected output, and a checkable completion condition; use the coordinator host's existing background-command completion rather than adding a scheduler or watchdog.
- Record **vendor, version, working directory, explicit session ID, output, error log, and exit status** per job in the task folder (no extra database; the 2026-12 trial run saved versions in a session metadata file, IDs/outputs/events under `calls/NAME/`, and exit codes in `calls/log`).
- **Resume only by explicit session ID**, never a "latest" shortcut in a concurrent team; run **one call per worker conversation at a time** (one trial run, 2026-12).
- Invoke the vendor executable directly (`claude`, `codex`, `agy`), not an AgentChute `ac` enrollment shim, and keep ordinary auth and scoped permissions where possible (unattended calls do not require blanket approval bypass).

Stage 1 (one trial run, 2026-12) ran three worker hosts: `claude` (2.1.337; help read on 2.1.340), `codex` (0.174.0; help read on 0.174.0), and `agy` (1.5.25; help read on 1.5.26). Gemini CLI (`gemini`) and Antigravity CLI (`agy`) are distinct; no other hosts were run in Stage 1. All three were driven via a small shell helper `bin/call` (answers at `calls/NAME/out-N.md`, log at `calls/log`; one trial run, 2026-12):
- [RUN] `sh bin/call start impl|review|docs PROMPTFILE` (one trial run, 2026-12)
- [RUN] `sh bin/call resume impl|review|docs PROMPTFILE` (one trial run, 2026-12)

The helper runs each host command below in the background (`&`) and saves its process id to `calls/NAME/pid` (one trial run, 2026-12), which `pending` and `wait` need.

#### Claude Code (`claude`, Stage 1 `impl`)
- **ID:** [RUN] `sid=$(uuidgen | tr 'A-Z' 'a-z')` — caller-generated lowercase UUID saved to `calls/impl/session` (one trial run, 2026-12).
- **Start:** [RUN] `claude -p --session-id "$sid" --model opus --effort high --permission-mode bypassPermissions < "$pf" > "$out" 2> "$ev"` (one trial run, 2026-12).
- **Continue:** [RUN] `claude -p --resume "$sid" --model opus --effort high --permission-mode bypassPermissions < "$pf" > "$out" 2> "$ev"` (one trial run, 2026-12).
- **Answer:** read stdout from `$out` (`calls/impl/out-N.md`); `$ev` captures stderr only (one trial run, 2026-12).
- **Non-bypass alternative:** [LIVE 2026-12-09] `claude -p --session-id "$sid" --permission-mode acceptEdits --setting-sources user < "$pf" > "$out" 2> "$ev"` (`claude --help`).

#### Codex CLI (`codex`, Stage 1 `review`)
- **Start:** [RUN] `codex exec --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check -o "$out" - < "$pf" > "$ev" 2>&1` (one trial run, 2026-12).
- **Continue:** [RUN] `codex exec resume "$sid" --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check -o "$out" - < "$pf" > "$ev" 2>&1` (one trial run, 2026-12).
- **ID & answer:** read final message from `-o "$out"` (`calls/review/out-N.md`); extract `"thread_id"` from JSONL `$ev` with [RUN] `sed -n -E 's/.*"(thread_id|conversation_id)":"([^"]+)".*/\2/p' "$ev" | head -n 1` (one trial run, 2026-12).
- **Non-bypass alternatives:** [LIVE 2026-12-09] `codex exec -s workspace-write --disable hooks --disable memories --json -o "$out" - < "$pf" > "$ev" 2>&1` (`codex exec --help`, `codex features list`); resume omits `-s`: [LIVE 2026-12-09] `codex exec resume --disable hooks --disable memories --json -o "$out" "$sid" - < "$pf" > "$ev" 2>&1` (`codex exec resume --help`).

#### Antigravity CLI (`agy`, Stage 1 `docs`)
- **Start:** [RUN] `agy -p "$(cat "$pf")" --dangerously-skip-permissions --output-format stream-json < /dev/null > "$ev" 2>&1` (one trial run, 2026-12).
- **Continue:** [RUN] `agy -p "$(cat "$pf")" --conversation "$sid" --dangerously-skip-permissions --output-format stream-json < /dev/null > "$ev" 2>&1` (one trial run, 2026-12).
- **ID & answer:** extract `"conversation_id"` from `$ev` with the `sed` pipeline above (one trial run, 2026-12), then extract `result.response` from the last result event:
  - [RUN] `grep '^{"event":"result"' "$ev" | tail -n 1 > calls/docs/result.json` (one trial run, 2026-12)
  - [RUN] `plutil -extract result.response raw -o - calls/docs/result.json > "$out"` (macOS `plutil`, one trial run, 2026-12; falls back to copying `result.json` on failure).
- **Non-bypass alternative:** [LIVE 2026-12-09] `agy -p "$(cat "$pf")" --mode accept-edits --sandbox --output-format stream-json < /dev/null > "$ev" 2>&1` (`agy --help`).

### 3. Recovery

- **Exit 0 is not a checked result:** a zero exit status, startup event, or nonempty output means only that the process finished; the coordinator still checks deliverables and tests (one trial run, 2026-12), and preserves any reported blocker rather than treating it as completion.
- **Dead call:** nonzero exit (e.g. `rc=137` on `SIGKILL`; one trial run, 2026-12) or empty `$out` leaves `calls/NAME/pid` on disk. Inspect the saved session, error log, and workspace files before resuming so side effects are not blindly repeated, then run [RUN] `sh bin/call resume NAME PROMPTFILE` (one trial run, 2026-12) telling the worker it was cut off, to check what it already did, and finish.
- **Restarted coordinator:** a pre-restart background command that is still running sends no completion notice to the new host (not observed in Stage 1 because both workers died on stop; the restarted coordinator did receive Claude Code's `stopped` task notice for the stopped commands; one trial run, 2026-12). Run [RUN] `sh bin/call pending` (one trial run, 2026-12): exits `0` silently when clear, or `2` with stderr naming each `calls/*/pid` and advising `resume` (dead PID) or `wait` (live PID). Stage 1 wired this as a `SessionStart` hook (`asyncRewake: true`) in `.claude/settings.local.json`: [RUN] `cd "$CLAUDE_PROJECT_DIR" && sh bin/call pending` (one trial run, 2026-12). Because Claude Code's own stopped-commands notice also fired, which one alone woke the coordinator is `unknown` (one trial run, 2026-12).
- **Reconnect only when status and output are recoverable:** after a restart, reconnect to a surviving job only if the host or wrapper can recover both its exit status and output; process detachment alone proves neither. Stage 1's [DOC] `sh bin/call wait NAME` polls PID liveness every 5 s, runs `finish`, checks nonempty `$out`, and removes `calls/NAME/pid`, but cannot recover the detached child's exit code (it logs `rc=-`; trial helper script, unrun). It was never exercised live because both running workers died with the coordinator (one trial run, 2026-12).
- **Surviving coordinator stop (detach probe):** in a macOS Claude Code 2.1.337 probe (one trial run, 2026-12), plain background children (current `bin/call`) and `nohup` children died on coordinator `SIGTERM` and survived `SIGKILL`; children in their own session (`own-session-child`, `own-session-reparented`) survived both `SIGTERM` and `SIGKILL`. The exact probe shell command is `unknown` (not recorded in the probe notes), and `setsid` was not found on the test machine (2026-12). Unrun macOS launcher that writes the real child PID (not a wrapper PID) to `$d/pid` and propagates exit status while the caller lives (exit status is still lost if the parent dies):
  - [HELP] `python3 -c 'import pathlib,subprocess,sys; p=subprocess.Popen(sys.argv[2:],start_new_session=True); pathlib.Path(sys.argv[1]).write_text(f"{p.pid}\n"); rc=p.wait(); sys.exit(128-rc if rc<0 else rc)' "$d/pid" <cmd> [args...]` (help output only: `python3 -h`, `help(subprocess.Popen)` `start_new_session`, `help(pathlib.Path.write_text)`). Untested end-to-end with `bin/call wait`.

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
- **How Stage 1 avoided it:** (1) ran in a fresh directory initialized as its own Git repository with no agentchute pool or hooks (one trial run, 2026-12); (2) stripped session and bus env vars before launching any worker:
  - [RUN] `for v in $(env | sed -n -E 's/^(CLAUDECODE|CLAUDE_CODE_[A-Za-z0-9_]*|AGENTCHUTE_[A-Za-z0-9_]*|REX_[A-Za-z0-9_]*)=.*/\1/p'); do unset "$v"; done` (one trial run, 2026-12)

### 5. Limits

- **No live terminal visibility:** there is no terminal to watch and no way to steer while a worker runs; the event and output files (`$ev`, `$out`) can be read while it runs (one trial run, 2026-12).
- **No peer-to-peer messaging, mid-run steering, or consumer-app chat continuity:** workers answer only the coordinator; worker-to-worker talks and a person stepping in mid-run were not tested (one trial run, 2026-12), and CLI sessions do not substitute for consumer-app conversations.
- **No delivery receipt on crash:** if a worker dies before writing events (observed as an empty turn-2 event file in one trial run, 2026-12), a restarted coordinator cannot tell from the event log alone whether its prompt arrived; inspect the saved session and the work folder before sending again, because sending again can repeat finished work.
- **No mail guard, remote hub, token log, or real-repo safety defaults:** two machines were not tested, there is no AgentChute guard, there is no built-in per-call token logging, and Stage 1 ran with permission checks off (one trial run, 2026-12).
- **Helper constraints & thin evidence:** one call per worker at a time, macOS-only `plutil` extraction for `agy`, and one Stage 1 run on short (<1 min) worker calls where `wait` never ran (one trial run, 2026-12).
