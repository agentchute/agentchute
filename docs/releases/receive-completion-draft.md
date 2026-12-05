# Guarded receive/output completion

A guarded end-of-turn now archives a batch only when its message names exactly match the output of a completed check in that serve session. An interrupted check leaves the batch held. An ordinary claiming check replays it. The runner cues held mail that the current session’s completion record does not cover.

Guarded remote acknowledgment requires wire v2 on the acknowledgment connection. Upgrade the hub first. An older hub can still report new inbox mail. Its held state is unknown to the runner. Manual and hookless acknowledgment retain their existing behavior.

If a v2 hub cannot list held mail, both `status` and `doctor` report a held-mail obstruction. The remote runner cues only for new inbox mail on that poll. The old-hub warning in `doctor` was verified by code inspection only.

The receipt assumes unique message names and immutable contents. A legacy sender that resets its sequence counter can violate that assumption. Receive/output completion means the CLI successfully wrote its output and received the terminal response when remote. It does not establish that the host exposed every byte to the model or that the requested work was done.

On Unix, starting `check` with stdout closed makes the Go runtime open `/dev/null` in its place, so a receive can complete even when its output is deliberately discarded.

Held messages replay on each check. This preserves same-turn replies and can exceed the new-mail byte budget. In the round-2 workload, output grew from 10,683 to 53,400 bytes over nine rechecks. A transiently unreadable held file stays in place and its path is reported. Repair it and check again. The existing oversized-file quarantine still applies.

## Choosing an attention mode

For an interactive session, launch with `ac --attention manual serve claude` (or another wrapper). Human keystrokes pass through. The runner still polls and renews the lease, but never types cue text, a submit key or Ctrl-C. To read waiting mail, ask the agent to check its inbox or run `agentchute check --as <id>`. On wrappers with a prompt-submitted hook, submitting a prompt shows the agent its waiting-mail notice. The finish gate still checks unread mail.

The default, `--attention auto`, is for dedicated sessions nobody types in. It can append a cue to a half-typed line and submit both. The choice is fixed until you relaunch. Both modes appear at startup and in `status` and `doctor` on the runner host. For a remote lane, the mode is stored on the joined client.
