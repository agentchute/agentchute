# Native wake: result of the real-coordinator trial

Written for review on 2026-12-09 from the trial record of 2026-12-06. This is evidence, not a rollout decision. Rollout stays separate.

## What was tried

A way to wake an idle Claude Code session when mail arrives, without the runner typing into the terminal. A hook owned by Claude Code (`asyncRewake` on session start and on turn end) runs a small waiting helper; the runner writes to that helper where it would otherwise type the cue.

| | |
| --- | --- |
| Candidate | commit `1d2b8f3565bdd4c9ec6b1373357bff7f3694cd6c`, local branch `exp/native-wake`, not pushed |
| Switch | one environment variable naming the lane, set at launch; without it the hook line does nothing |
| Lanes | the coordinator (`claude-code`) and one worker (`opus-xhigh`), each restarted once with its conversation resumed |
| Not touched | the installed program, the other two lanes (typed cue as before), any other team |
| Work done on it | one ordinary delegated and reviewed task: three research passes, nine asks, nine replies, one report |
| Time | 2026-12-06, 21:11 to 21:37 UTC |

## Result

Counted from each lane's runner log and the coordinator's record of its own turns.

| | Coordinator | Worker |
| --- | --- | --- |
| Mails arrived | 10 | 3 |
| Mails read | 10 | 3 |
| Native wake requests written by the runner | 8 | 3 |
| Wakes followed by an inbox read | 7 | 3 |
| Redundant wakes | 1 | 0 |
| Mails read with no wake needed | 3 | 0 |
| Lines typed into the session by a runner | 0 | 0 |
| Human nudges, rescues or interrupts after the restart | 0 | 0 |

**Passed:** worker mail woke the idle coordinator and the task reached its result with no person and no typed cue.

Seen for the first time in this trial: a session started with resume is woken by the session-start helper; two native lanes work in one pool.

## Problems seen

1. One redundant wake. Mail arrived while the coordinator was in a turn. The end-of-turn check made it read that mail in the same turn. The helper started by that same turn end then delivered a wake for mail already read. Cost: one empty extra turn. Nothing lost. Left as found.
2. Mail that arrives mid-turn logs one "no session hook is waiting" line. Expected.
3. The cue text the model sees is followed by a stray escaped closing tag. Display only.

## Limits, stated plainly

- **Interruption is not exercised.** When a person interrupts a turn, the host runs no end-of-turn hook, so no helper is waiting and native wakes stop for that session until a later turn ends normally. No turn was interrupted in the trial. How long a lane stays deaf, and whether anything short of a finished turn re-arms it, is unknown.
- Not exercised: a draft sitting in the prompt, an open permission prompt.
- The model sees the wake as a hook message, not as a person's prompt.
- The helper's time limit must be set long, or the host ends it.
- The wake signal is exit status 2. A program without the helper subcommand also exits 2, which would wake the session in a loop. The candidate avoids this by having the runner export its own path and the hook run only that.
- Shown only on Claude Code. The other hosts keep the typed cue.

## Status

The trial is over. On 2026-12-09 all four lanes' runners were the installed program with no trial switch set. The installed default was not changed by the trial. The candidate is unmerged.

Missing for a fuller verdict: one deliberate interruption on a native lane. It is not part of this milestone.
