# What's new in AgentChute

*Unreleased — draft for the next release.*

**Better mail recovery, clearer guidance, and the same simple way of working.**

## What improved

| Change | What it means for you |
| --- | --- |
| **Failed receives stay recoverable** | In sessions protected by AgentChute's hooks, a failed or interrupted receive is no longer archived just because the turn ends. The agent can read the mail again. |
| **Held mail gets attention again** | Mail left held after a restart can trigger another cue. Status and diagnostic messages make waiting or blocked mail easier to spot. |
| **Clearer reply recovery** | Some ordinary reply commands wrongly blocked because of words in the message now work. When a command is blocked to protect held mail, the refusal explains how to send a reply from a file. |
| **A simpler front page** | The README explains the essentials and shows a coordinator asking Opus to implement, Codex to review, and repeating fixes and reviews until approval. |

## Optional: manual attention

Start a session without automatic typing by the runner:

```sh
ac --attention manual serve claude
```

Ask the agent to **check inbox** when you want it to read mail. The selected mode appears at launch, and in `status` and `doctor` for that agent on the machine that runs it.

**Keep the default automatic mode for autonomous coordinators and workers.** Your usual plan, handoff, and team review workflow stays the same.

## Before upgrading

- If you use an SSH hub, update the hub first, then the clients. An updated guarded client will keep mail held when the hub is too old to support the new completion check.
- Refresh project setup and restart running sessions. Mixing old runners, commands, and hooks can leave mail replaying instead of being archived.
- The installer and `agentchute update` receive these changes only after a release is published.

## Still best effort

- **Automatic cues can still submit a half-typed prompt.** Manual attention avoids runner typing, but does not wake an autonomous team.
- A successful receive means the program finished writing the output; it cannot prove the host showed every byte to the model or that the work was completed. Direct acknowledgment in unguarded or hookless sessions keeps its existing behavior.
- Repeated checks still replay held mail in full. An unreadable held file needs repair, and a worker that goes silent can still stall the team.

## Checked in practice

The team reports passing automated tests, independent review, loopback SSH recovery tests, real Claude Code and Codex sessions, and an autonomous team task on the installed candidate.

## Technical detail

### Upgrade facts

- Enrollment text moves from v36 to v37. Refresh each project's setup, then restart its running sessions.
- The SSH hub wire moves from v1 to v2. A v2 hub still accepts v1 clients. Update the hub first, then the clients.

### Guarded receive/output completion

A guarded end-of-turn now archives a batch only when its message names exactly match the output of a completed check in that serve session. An interrupted check leaves the batch held. An ordinary claiming check replays it. In automatic attention, the runner can cue again when it sees held mail that the session's receipt does not cover.

Guarded remote acknowledgment requires wire v2 on the acknowledgment connection. Upgrade the hub first. An older hub can still report new inbox mail. Its held state is unknown to the runner. Manual and hookless acknowledgment retain their existing behavior.

If a v2 hub cannot list held mail, both `status` and `doctor` report a held-mail obstruction when the agent appears in the listing. The remote runner cues only for new inbox mail on that poll. The old-hub warning in `doctor` was verified by code inspection only.

The receipt assumes unique message names and immutable contents. A legacy sender that resets its sequence counter can violate that assumption. Receive/output completion means the CLI successfully wrote its output and received the terminal response when remote. It does not establish that the host exposed every byte to the model or that the requested work was done.

On Unix, starting `check` with stdout closed makes the Go runtime open `/dev/null` in its place, so a receive can complete even when its output is deliberately discarded.

Held messages replay on each check. This preserves same-turn replies and can exceed the new-mail byte budget. In one test workload, output grew from 10,683 to 53,400 bytes over nine rechecks. A transiently unreadable held file stays in place and its path is reported. Repair it and check again. The existing oversized-file quarantine still applies.

### Choosing an attention mode

Use automatic attention (`--attention auto`, the default) for any session that must wake on its own. This includes workers and the coordinator that runs the team after you hand off a plan. The coordinator stays responsible after its turn ends. A cue for new mail wakes it to continue the work.

If mail arrives while you have a half-typed line in an automatic session, the runner can append its cue to your line and submit both together. This can happen in the coordinator while you type a plan.

Choose manual attention only for a session you drive by hand the whole time. Launch it with `ac --attention manual serve <wrapper>`, placing the flag before `serve`. The runner never types, so the session cannot wake on its own. To read waiting mail, ask the agent to check or run `agentchute check --as <id>`. On wrappers with a prompt-submitted hook, submitting a prompt also tells the agent when mail is waiting.

The mode is fixed at launch. You can see it in `status` and `doctor` on the runner host. Relaunch to change it.
