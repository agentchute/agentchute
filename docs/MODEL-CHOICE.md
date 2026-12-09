# Model and Effort Choice for Direct Calls

Companion to [`DIRECT-CALLS.md`](DIRECT-CALLS.md). The coordinator chooses vendor, model, and effort explicitly on each call — no automatic chooser, and nothing added to the AgentChute program.

## The rule

Pick by three things: how unclear the job is, how much a mistake costs, and how easily the result can be checked. Not by file type.

| Job | Send it to | Effort |
| --- | --- | --- |
| A plain command can do it (a search, a test run, a diff) | no model; run the command | none |
| Narrow work that a test or diff decides | a faster, cheaper model | low |
| Ordinary building, fixing, writing | the general model the team already trusts | medium |
| Unclear diagnosis, protocol or crash-recovery design, big decisions | the strongest model | high, more only for a named reason |

**Reviews are a separate rule and never go down.** A review of important work runs in its own conversation, on the strongest model, preferably from a different vendor than the author, and gets the requirements and the evidence rather than the author's summary.

Why reviews never go down: a cheap review that wrongly says "pass" looks like a fast, cheap success in any record. So cost and a count of clean verdicts must never be the reason to lower a review. What may inform it: misses found later, and what independent reviews have really caught (later misses are evidence, not the only evidence; no new scoring system).

## Practice

1. Write the model and effort on the Start line and repeat them on the Continue line. Use the full model name, not a moving nickname, and no silent fallback model.
2. Keep one short note in each job folder (`"$job/meta"` plus outcome): asked-for model and effort, and served model and effort where the tool reports them (`unknown` where it does not); time until the work was accepted, rework included; tokens where reported; any miss found later.
3. Let ordinary jobs test the table. Change it at a team review when the notes show a bad match.
4. Model names change fast, so this guidance and current names live here beside the recipe, not inside the recipe block.

## Names today (observed 2026-12-09)

Model names change often — re-check installed tools before pinning a name.

Defaults observed on 2026-12-09 (empty model/effort):
- **Claude Code (`2.1.340`):** `claude-opus-5-5`
- **Codex (`0.174.0`):** `gpt-6.2-astra` at effort `xhigh`
- **Antigravity (`1.5.26`):** not reported in its event stream (list available names with `agy models`)

Accepted by the installed tools on 2026-12-09 (unranked; quality is not stated here):
- **Claude Code (`2.1.340`):** `claude-haiku-5-5`, `claude-sonnet-5-5`
- **Codex (`0.174.0`):** `gpt-6-luna`, `gpt-6.2-sol`
- **Antigravity (`1.5.26`):** `gemini-4-hydrogen-low`, `gemini-4-carbon-medium`

## First evidence (2026-12-09)

One job, six workers: a small Go function with every edge case written in the task, decided by a hidden 70-row test and a 200,000-input comparison with a reference, then read blind by a senior reviewer. Two cheaper models per vendor, at low and medium effort (the six names above). All six were correct. Four were accepted as written; two needed a small non-behaviour repair (a stray cache folder with unformatted code; a missing doc comment). Times ran from 9 to 127 seconds.

What this supports: row 2 of the table. A fully specified job that a test decides can go to a cheaper model, checked by the test and a short senior read. What it does not show: anything about unclear jobs, design or review. The reviewer's own verdict was that the task was too easy to separate models, and no strongest-model control was run.

## Facts and limits

- Start model and effort flags (`claude --model` / `--effort`, `codex -m` / `-c model_reasoning_effort=`, `agy --model` / `--effort`) were run live on 2026-12-09; the Continue lines with model/effort set have not been run and remain `HELP` only until first used.
- Outside a git repository, Codex exits 1 at once with `"Not inside a trusted directory and --skip-git-repo-check was not specified."`; adding `--skip-git-repo-check` (listed in `codex exec --help` and `codex exec resume --help`) made it run. Inside a git repository it ran without that flag.
- `"high"` is not one scale across vendors.
- Served model and tokens: Claude Code's session record names the served model, while its plain text output (`-p`) has no token count; neither Codex events nor Antigravity `stream-json` events name the served model (record requested values in `"$job/meta"` and `unknown` for served).
- Antigravity model names carry an effort tier (for example `gemini-4-carbon-medium`) and `agy` also takes `--effort`; on 2026-12-09 the same level was passed in both, and which wins when they differ was not tested.
- Antigravity 1.5.26 had no CLI switch to disable project hooks. In the trial repository, its mailbox hooks ran at start and continue, failed on missing identity, and left the measured pool state unchanged. In the empty folders used for the model trials, there were no project hook files.
- Keeping job records in `calls/` inside the worker folder dirties that folder; to leave it clean, keep `"$job"` at an absolute path elsewhere and `cd` to the work folder just before the vendor line.
