# Guarded receive/output completion

A guarded end-of-turn now archives a batch only when its message names exactly match the output of a completed check in that serve session. An interrupted check leaves the batch held. An ordinary claiming check replays it. The runner cues held mail that the current session’s completion record does not cover.

Guarded remote acknowledgment requires wire v2 on the acknowledgment connection. Upgrade the hub first. An older hub can still report new inbox mail. Its held state is unknown to the runner. Manual and hookless acknowledgment retain their existing behavior.

If a v2 hub cannot list held mail, both `status` and `doctor` report a held-mail obstruction. The remote runner cues only for new inbox mail on that poll. The old-hub warning in `doctor` was verified by code inspection only.

The receipt assumes unique message names and immutable contents. A legacy sender that resets its sequence counter can violate that assumption. Receive/output completion means the CLI successfully wrote its output and received the terminal response when remote. It does not establish that the host exposed every byte to the model or that the requested work was done.

On Unix, starting `check` with stdout closed makes the Go runtime open `/dev/null` in its place, so a receive can complete even when its output is deliberately discarded.

Held messages replay on each check. This preserves same-turn replies and can exceed the new-mail byte budget. In the round-2 workload, output grew from 10,683 to 53,400 bytes over nine rechecks. A transiently unreadable held file stays in place and its path is reported. Repair it and check again. The existing oversized-file quarantine still applies.

## When someone is typing

In a guarded Claude Code, Codex or Muse session, a key or a right or middle mouse button press pauses automatic cues and interrupts until the host reports a submitted prompt within five seconds after the person's last plain Enter. A Claude launch with a prefilled prompt starts paused. Dedicated sessions that receive only terminal replies continue to get cues.

When mail is waiting, `status` and `doctor` show “cue waiting … for a prompt to be submitted in this session” and the command `agentchute check --as <id>`. When the runner has yet to see a submission, the diagnostic also says “no prompt-submitted note seen in this serve session”. Submit your prompt in that session to resume automatic cues. Clearing the line, approving a dialog or pressing Enter without submitting a prompt leaves the pause in place. A remote lane's draft state is visible on its runner host. “Cue parked at last runner observation” still describes a cue waiting for another reason.

Claude Code can restore a stashed draft after a genuine submission. For example, type a draft, stash it with Ctrl+S, type a question and press Enter. A cue can then append to the restored draft. A background or queued hook arriving within five seconds of an Enter swallowed by a dialog or paste can also release a cue onto an existing draft.

The `after-grace` and `always` interrupt policies can interrupt whatever is running, including a prompt the person just submitted. Use the default `after-idle` policy for draft protection.

In a local Codex lane, a submit hook whose working directory is outside the control repo is ignored. Hidden Codex threads share the lane's identity and serve token. If automatic cues stay paused for this reason, relaunch the lane from inside its control repo.

A queued prompt whose hook runs outside the window leaves cues paused until the next ordinary prompt submitted while idle. Built-in slash commands and shell mode may skip the hook. Left-click, wheel, focus, theme changes and unrecognized CSI reports allow a dedicated session to continue receiving cues. Muse has automated coverage only for this rule. Unguarded sessions, Gemini CLI, Antigravity and Grok keep their previous cue behavior.

## Upgrading

1. On the hub host, run `agentchute update` in its control repo first. It refreshes the executable, dispatcher and configured hooks. Use the same command for a standalone local pool. If a hub entry in `authorized_keys` points to a different executable, rerun `agentchute hub authorize` with the upgraded binary and the same agent, pool and public key.
2. From inside each joined checkout, run `agentchute update --no-resync`, then `agentchute shims install --force` and `agentchute hooks install --wrapper all --scope repo --force`. Check that `command -v agentchute` resolves to the upgraded executable, since an older copy earlier on `PATH` takes precedence. Remove or correct any stale `AGENTCHUTE_BIN` export in your shell profile, since it overrides the dispatcher and hooks and `doctor` omits it from its version comparison.
3. Exit and relaunch **every** serve session with its usual `ac serve <wrapper>` command and lane ID. A running supervisor still uses the executable it started with.
4. Run `agentchute doctor --as <id>`. On a local pool, check `binary_identity` and `hook_file_presence`. On a joined client, compare the release in `hub_identity` to local `agentchute --version` and confirm wire v2. Joined-client doctor skips the local executable and hook checks. Relaunching is how you pick up the new runner. For Codex, also confirm the relaunched session trusts the refreshed hooks and starts guarded. After answering a folder-trust or hook-review dialog, submit one ordinary prompt such as `check inbox` to resume cues.
