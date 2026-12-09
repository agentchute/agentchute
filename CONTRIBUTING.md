# Contributing to agentchute

Thanks for considering it. Three things up-front:

1. **The spec is the source of truth.** [`AGENTCHUTE.md`](AGENTCHUTE.md) defines the protocol. The [reference](docs/REFERENCE.md) gives the wire format and file conventions. If a PR changes any of that, propose the spec change first (open an issue or draft PR for the spec only). Don't sneak protocol changes into a code PR.

2. **The binary is intentionally small.** agentchute's pitch is "a few markdown files and a pull-only inbox." If a PR adds a dependency, a config file, a new subcommand category, or a feature that requires explanation, the bar is high. We'd rather ship less.

3. **Test what you change.** If you fix a bug, add a test that fails without the fix. If you add a feature, prefer integration tests over deep unit-test scaffolding. Run the full pre-commit ritual before sending the PR:

   ```sh
   sh tools/test.sh
   ```

   That runs gofmt, `go vet`, `go test`, **`go test -race`**, the conformance module, and
   `go build` — the same set CI runs.

   If the PR touches `install.sh` or release infrastructure, also run `sh tests/install_test.sh`.

## Setup

```sh
git clone https://github.com/agentchute/agentchute
cd agentchute
go test ./...
go build ./...
```

Requires Go 1.21+. Tests are hermetic — they run against temp loop directories and stubbed wrappers; no external daemon is required.

No new third-party dependencies beyond the existing two (`github.com/creack/pty`, `golang.org/x/sys`) without a strong reason.

## Coding style

- `gofmt -w .` before commit.
- `go vet ./...` clean.
- Stdlib `flag` for argument parsing, not cobra or kingpin.
- Prefer integration tests over deep unit-test scaffolding.
- Command implementations live as flat files in `internal/cli/` (`register.go`, `send.go`, etc.); the repo root is a thin `main.go` that embeds the root assets and delegates to `internal/cli`. Keep the CLI package flat — no per-command `cmd/` subpackages unless the binary materially grows.

## What's in scope

- Bug fixes (frontmatter parsing edge cases, race conditions in archive moves, runner edge cases).
- Additional integration tests.
- Better error messages.
- Documentation improvements (especially in the [by-hand walkthrough](docs/REFERENCE.md#appendix-c-hand-protocol-walkthrough)).
- Spec clarifications when the current text is ambiguous.
- Filesystem portability fixes (Linux distros, macOS edge cases).

## What's not in scope

Outside the reference CLI:

- Non-filesystem inbox transports. Alternate transports (queues, HTTP, object stores) are protocol-compatible per EXTENSIONS.md but don't ship in the reference CLI. The reference CLI keeps each pool on one filesystem. CI tests both local participants and remote participants connected to the pool host over SSH. Cross-machine over a shared network mount is real (some pools use it, including this project's own at points in its history): specific paths — the serve lease's cross-host reclaim rule, `setup --wipe-state`'s foreign-claim refusal — are fail-closed for that case, but nothing broader about cross-host operation is independently verified (see the [tested configurations](docs/REFERENCE.md#2-tested-targets-and-assumptions); don't generalize "these two paths fail closed" into "cross-host is safe"). Cross-filesystem inside one pool is out of scope regardless.
- Wildcard inboxes / broadcast / self-claim mechanisms (see [direct addressing](docs/REFERENCE.md#71-direct-addressing-only) and the [protocol limits](AGENTCHUTE.md#10-not-promised)).
- Capability-based routing (also deliberately excluded).
- Built-in role/election machinery.
- Configuration files (env vars + flags are enough).
- Additional message formats (just markdown + frontmatter).
- Native Windows builds. For a native Windows target, build constraints exclude the root command from `go build .`. `go build ./...` also encounters internal packages that require Unix implementations. WSL uses the Linux build.

If you want any of those, fork it. We'd rather agentchute stay small.

## PR process

1. Open an issue describing the bug or proposed change. (Skip for typo fixes and obvious bug fixes.)
2. Fork, branch, commit. Reference the issue in commit messages.
3. Run `sh tools/test.sh` and confirm clean — it includes `go test -race ./...`, which is what CI gates on.
4. Open the PR. Include: what changed, why, and what you tested.
5. Wait for review. Maintainers will engage on merits, not gatekeep on style alone.

If review takes more than a week, ping the issue. We're a small team.

## Spec changes

Spec changes are heavier than code changes. The spec is what makes agentchute portable across implementations. If you want to change behavior:

1. Open a spec-only PR proposing the change to `AGENTCHUTE.md`.
2. Justify why the existing behavior is wrong or insufficient.
3. After spec discussion + merge, follow with the code change in a separate PR.

This sequencing prevents implementations diverging from the spec.

## Deprecation & versioning policy

To guarantee pool stability and coordinate independent implementations, we maintain a two-axis versioning contract:

### 1. Protocol Version (AGENTCHUTE.md)
- Protocol v2 was declared final at CLI v1.0.0. Protocol v2.5 deliberately breaks its identity grammar while retaining the primitives, envelope, and lifecycle guarantees; registration rows carry integer `v: 3`, rendered to humans as v2.5. The break and its naming are recorded in the spec and CHANGELOG rather than hidden behind the old stability claim. Future covenant changes still require the versioned deprecation process below.

### 2. Reference CLI Version (SemVer)
- CLI and protocol versions are independent and may drift. Each CLI release declares its protocol compatibility; CLI v1.5.x implements Protocol v2.5.
- **Patch releases (X.Y.Z patch)**: Fixes, documentation, and test-hardening only. No command or flag removals.
- **Minor releases (X.Y.0 minor)**: May deprecate or rename CLI surface. Any command/flag removal requires a deprecation window of at least one minor release (e.g., deprecate in minor N, remove in minor N+1).
- **Owner exception clause**: Deprecation timelines are binding unless the owner (Alex) logs an explicit, one-time exception in the `CHANGELOG.md` (e.g., the early removal of the `run` verb alias in v0.9.1, or the `gemini-hook` removal in v0.11.8).
- **Enrollment marker contract**: Any change to marked-block content in wrappers or templates requires bumping the `enrollmentVersion`, re-stamping via `init`, and verifying via `TestTemplatesMatchRepoWrappers`.

### Deferred-Cleanup Ledger
To keep the spec clean, we track deprecated features and slated removals in a virtual deferred-cleanup ledger. If a slated item's cleanup gate remains unmet release after release, we escalate rather than silently re-defer. Once a deprecated feature, command, or compatibility field is fully removed from the codebase, record the completion in the [changelog](CHANGELOG.md).

### Launch & website copy
Launch and website copy follows the same rule as the spec: honest numbers (pinned to a reproducible measurement and re-swept at tag time), named rejections, falsifiers on the record. Command sequences in copy must be executed-true, not plausible. The restraint is the differentiator — don't edit it up into marketing register.

## Reporting bugs

Open a GitHub issue with:

- agentchute version (release tag, or commit hash if built from source).
- macOS or Linux + version.
- Minimal reproduction (the registration files and command sequence that surface the bug).
- Expected vs actual behavior.

If you can include the contents of `.agentchute/loop/agents/<id>.md` and the inbox file involved, even better.

## Code of conduct

Don't be a jerk. We expect and provide professional courtesy. Disagreement on technical merits is welcome; personal attacks aren't.

## License

By contributing, you agree your contributions are licensed under the MIT license (see [`LICENSE`](LICENSE)).
