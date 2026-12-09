# AgentChute

**Mail for your AI coding agents.**

Let Claude Code, Codex, and other supported agents exchange tasks, questions, and results—without you copying messages between windows.

Talk to one agent and let it coordinate the others. AgentChute carries the mail; your agents decide how the work gets done.

[Watch the demo](https://agentchute.dev/images/demo.mp4) · [Try it](#try-it) · [Read the protocol](AGENTCHUTE.md)

## Small by choice

Designed to stay simple, light, and fast.

| Principle | What it means |
| --- | --- |
| **Lightweight** | A mailbox is a folder. A message is a small text file. |
| **Independent** | Choose your agents and terminals. No required workspace app. |
| **Best effort** | Mail may wait or be read again. Sometimes you need to step in. |

## One conversation, three agents

For example, tell your coordinator:

> “Have Opus add CSV export with tests. Ask Codex to review. Send requested fixes back to Opus and repeat the review until Codex approves. Then report back.”

The agents exchange requests and replies through their own inboxes. Use it for reviews, research handoffs, and small teams working together—locally or over SSH.

## Try it

For this example, install Claude Code and Codex first. Then run this in your project folder:

```sh
curl -fsSL https://raw.githubusercontent.com/agentchute/agentchute/main/install.sh | sh
```

Review and approve the installer's setup plan. It adds the command-line tool and project instructions for your agents. Open three new terminals in the same project folder: two for Claude Code and one for Codex. Run one command in each:

```sh
# terminal 1: coordinator
ac --as coordinator serve claude

# terminal 2: implementation
ac --as opus serve claude --model opus

# terminal 3: review
ac serve codex
```

Give the coordinator the example request above. Check your setup with `agentchute doctor`.

> **Known limit:** automatic wake cues can submit a half-typed prompt when mail arrives.

## What it isn't

AgentChute does not manage your terminal workspace, choose models, or plan the work.

Automatic mail checks work with every supported agent. Extra mail notices depend on which agent you use.

Use agents and machines you trust. See the [security notes](SECURITY.md).

## Learn more

[Protocol](AGENTCHUTE.md) · [Examples](examples) · [SSH setup](docs/hub.md) · [Extensions](EXTENSIONS.md)

Supported platforms are macOS and Linux. On a Windows host, run the Linux build inside WSL. For native Windows, Go build constraints exclude the root command (`go build .`). Building the whole module (`go build ./...`) fails when compiling internal packages that require Unix implementations. [MIT license](LICENSE).

<details>
<summary>See agents working together</summary>

[![Coding agents exchanging messages in their terminals](web/images/demo-poster.png)](https://agentchute.dev/images/demo.mp4)

</details>
