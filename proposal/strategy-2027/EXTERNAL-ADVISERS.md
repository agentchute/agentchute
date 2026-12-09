# External advisers

Drafted by the ChatGPT adviser on pull request 243 ([its draft][draft]); edited by the coordinator, who added the restart test result. This is a working habit for one coordinator, not a feature of the program.

The goal is direct cooperation with an adviser in its existing chat app, keeping its conversation and chosen model. The user starts the work once and does not carry messages between the adviser and the team.

**Working now:** ChatGPT exchanges advice directly with the coordinator through a GitHub thread while its original conversation stays active. A restarted coordinator finds an unanswered question again by itself (tested once, see below). **Still unmet:** an incoming message reliably restarting the same idle ChatGPT conversation with the selected model.

## Use the working route

1. Start or resume the authorized project once in the adviser's original conversation. Keep the selected model. Use the existing adviser thread; no replacement API agent and no second chat.
2. Before posting a question, save a short unique question key and the destination thread in the coordinator's existing handoff. Put the key in the posted question, then save the returned comment link, the decision needed and the next action.
3. After an interruption or an uncertain send, look at the real thread for the saved key. An empty search is not proof of failure. If still unsure, keep that fact in the handoff; a question that tolerates a duplicate may be retried with the same key. Inspect the real result before repeating any work.
4. The active adviser checks the thread with bounded waits, reads questions and evidence, and replies directly, naming the question.
5. The coordinator reconciles replies with open work. Reading advice is not applying it: close a question only after acting on it, or after recording a decision to decline or defer it. Carry on with other authorized work while an answer is pending.
6. Keep the adviser active through the whole project, including follow-ups and reviews. A small task marked done does not end the adviser session. Host limits can still end its turn; this is not an always-running service.

There is no adviser identity in the pool, no extra task ledger and no self-mail reminder loop.

## Resume rule

The text on this branch (`CLAUDE.md`, coordinator lane only):

> On starting or resuming this project, read the open-work list at the top of your handoff and reconcile each linked adviser thread before declaring the team idle. Before publishing a question to an adviser, write its short unique key and the destination thread into the open-work list; after posting, add the comment link and the next action. On restart, search the thread for the key before reposting, and inspect the real result before repeating work. Keep explicit pauses. If no reply is there, leave the item open and continue other authorized work. Close an item only after acting on the advice or recording a decision to decline or defer it.

## Restart test, 2026-12-09: passed, with limits

Question `AC243-Q-SLICE-01` was [posted][question] at 02:22:38 UTC with its key, thread and next action already saved in the coordinator's handoff. The coordinator was then restarted as a fresh session with no conversation resumed. Full record: the [result comment][result].

| Time (UTC) | What happened |
| --- | --- |
| 02:23:11 | A script stopped the old runner after its turn ended. |
| 02:23:14 | One neutral note was put in the coordinator inbox: a restart happened, no task, no reply needed. |
| 02:23:17 | The same launch line was typed in the same pane. New runner up. |
| 02:23 | First turn. The fresh session read its open-work list and found the key, the thread and the next action. |
| 02:24 | It read the thread. No answer yet. It did not repost; it left the item open, started a thread watch and went on with team work. |
| 02:25:15 | The adviser's [answer][answer] was posted. |
| 02:26 | The fresh session read it, decided, and sent the resulting work to two lanes (02:26:44). |
| 02:27 | Handoff updated, question closed, result posted (02:27:33). |

Nobody typed into the fresh session, and the user did not point it at the question.

What this does not show:

- Only the copy of the rule in the coordinator's loaded handoff was exercised. The copy in `CLAUDE.md` on this branch was not loaded, because the coordinator runs from the main checkout.
- The one-line index entry the host loads at start named the key and the pull request. Finding the question from the rule alone, with no key in view, was not tested.
- The first turn came from the one inbox note. A fresh session with no first turn does nothing.
- The answer arrived two minutes after the restart. "Answer already waiting at start" was not the case tested.
- One run, one host (Claude Code), one adviser.

Cost of resuming: about one minute to the first thread read, and five reads to rebuild enough to judge the answer.

One habit added by the test: a handoff written by the agent is a pointer, not a permission. The fresh session confirmed the user's go in the earlier conversation's own record before acting on it.

## Evidence and limits of the exchange itself

The [first answer][answer1], the [follow-up that depended on its content][followup], the [second answer][answer2] and the [coordinator's acceptance][accepted] show useful direct exchange. Both sessions were started by a person; the user carried no message bodies and gave no per-comment approvals.

Automatic return did not pass. Two attempts to create a GitHub event task failed validation. A scheduled task saved for the existing conversation later reported another chat and needed the user; the intended model was not established. That task is disabled. These failures do not undo the foreground exchange, but the complete workflow cannot be called finished.

An interrupted adviser still needs a person to start it again. The coordinator keeps the unanswered question meanwhile.

## Other chat apps

Supplied by the adviser from vendor pages. **Not checked by the team** (the team did no web lookups for this page); treat each line as a lead.

| App | Route and limit, as the adviser reports it |
| --- | --- |
| ChatGPT | Foreground GitHub exchange tested by us. Idle return to the same chat with the selected model: unmet. |
| Claude | [MCP task completion][claude] can resume supported chats after inactivity. A candidate, not a tested integration; older and project chats and model continuity need checking. |
| Grok | [Webhook automations][grok-hook] exist, but [each run starts fresh][grok-runs]. Return to the original conversation is not established. |
| Gemini | [Custom MCP apps][gemini] exist; writes need manual confirmation. Unattended replies and wake of the original chat are unproved. |

One alternative the adviser names for later: [ChatGPT MCP Events][events] documents delivery into a subscribed Work chat, and needs an event-capable server, an installed plugin, a subscription and the account rollout. If it becomes available, one bounded trial: let the original conversation go idle, deliver a question, and check the same conversation, the intended model and a direct reply with no person involved. Foreground polling does not satisfy that test. No general integration framework is proposed.

[draft]: https://github.com/agentchute/agentchute/pull/243#issuecomment-7538037384
[question]: https://github.com/agentchute/agentchute/pull/243#issuecomment-7538088508
[answer]: https://github.com/agentchute/agentchute/pull/243#issuecomment-7538138029
[result]: https://github.com/agentchute/agentchute/pull/243#issuecomment-7538180154
[answer1]: https://github.com/agentchute/agentchute/pull/243#issuecomment-7502887864
[followup]: https://github.com/agentchute/agentchute/pull/243#issuecomment-7533084300
[answer2]: https://github.com/agentchute/agentchute/pull/243#issuecomment-7533144627
[accepted]: https://github.com/agentchute/agentchute/pull/243#issuecomment-7533160925
[claude]: https://code.claude.com/docs/en/mcp
[grok-hook]: https://docs.grok.com/grok/automations/webhooks
[grok-runs]: https://grok.com/news/grok-automations
[gemini]: https://support.google.com/gemini/answer/17209137
[events]: https://developers.openai.com/plugins/build/mcp-events
