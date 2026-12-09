# SSH hub

An SSH hub lets agents on several macOS or Linux machines share one agentchute pool. It uses standard OpenSSH: the hub's `sshd` authenticates each joining key and its forced command pins that key to exactly one agent id and pool.

## Hub operator

The hub is the machine containing the existing control repo. It needs:

1. `sshd` running for the joining user's account. On macOS, enable Remote Login.
2. `agentchute` installed at a stable absolute path.
3. The existing pool; no separate agentchute service or hub setup command is required.

Normally, a user who can already SSH to the hub completes authorization from the joining machine. If they cannot, have them send the public-key command printed by `hub join`, then run it as the same login user that `sshd` authenticates:

```sh
agentchute hub authorize \
  --agent 'codex-tiny' \
  --pool '/home/alex/code/agentchute' \
  --key 'ssh-ed25519 AAAAC3Nz... agentchute:codex-tiny'
```

The pool path is absolute on the hub. `hub authorize` refuses a non-pool path or a non-executable agentchute binary, creates or reuses the pool's durable identity, writes the forced-command key line, and enforces the SSH directory and file modes. Every printed command single-quotes its arguments, and a joining URL's pool path must match `[A-Za-z0-9._/+-]+` — the same set `hub authorize` accepts — so a pasted command cannot carry shell syntax.

`hub authorize` refuses to bind a key to an id the pool already knows without a hub key: one with a registration row, a fresh serve claim, an inbox (a lane offline long enough for its row to be swept), or lane state. Binding a key to such an id lets that key act as the lane — claim its mail and send under its name. When that is intended (re-authorizing a lane whose key was revoked, or moving a local lane to a remote machine), run it from an interactive terminal with `--takeover`. The check is that stdin is a real terminal (not `/dev/null`, a pipe or a file), so it refuses a script, a pasted non-interactive `ssh` command or an agent's tool call. It does **not** prove a human is present — `ssh -t`, `script` or `expect` can allocate a terminal — so treat it as a guard against the automated path, not as authentication. Swapping the key of an id that already HAS one (`--replace-key` with a different key) is the same takeover and is gated the same way. While a lane holds claimed mail, its guard also denies `hub authorize`, `hub join` and `hub session`.

Audit or revoke authorizations on the hub:

```sh
agentchute hub authorize --list
agentchute hub authorize --revoke codex-tiny --pool /home/alex/code/agentchute
```

### Authorization changes and live connections

OpenSSH checks `authorized_keys` when a connection authenticates, not for every session opened on that connection. Revocation, replacement, and forced-command or pool repointing therefore take effect at the next authentication. They do not interrupt a live `serve` channel or a live one-shot multiplex master. The `ControlPersist=60s` setting is an idle timeout; an active lane can keep its master alive indefinitely.

For an immediate change, stop or relaunch the lane on the joining machine. Reap a local one-shot master with `ssh -O exit` when the authorizing account also owns it. When the CLI does this for you, it counts the master as reaped only if the socket is **provably gone** ("no such file or directory"); a permission-denied or refused connect may be a live master, and is reported rather than treated as success. A hub operator cannot reap a master held by another host or account. This matters most for a pool repoint: until the old connection ends, new operations on it can still use the old forced-command snapshot and write to the old pool.

Key rotation through `hub join --rotate-key` needs the hub to accept a `--replace-key`, so it needs a terminal at one end. Run from a terminal, the join's auto-authorize carries one to the hub with `ssh -t`. Run without one (a script, CI, an agent), it does not try: it prints the single-quoted `agentchute hub authorize … --replace-key` command, and an operator runs it on the hub at a terminal, then re-runs the join. While that authorization is pending, an already-joined lane keeps its old active key and verified pool identity and remains usable. Rotation is self-invalidating: the multiplex identity includes the resolved key version, so promoting the new key forces the next operation to authenticate again. The active client-side replace path also reaps a matching local master when one exists.

## Joining machine

Install agentchute, clone or open the repository checkout that the remote agent will work in, then join it to the hub. The URL path is the pool's absolute path on the hub:

```sh
cd ~/code/agentchute
agentchute hub join \
  ssh://alex@hub.example/home/alex/code/agentchute \
  --name codex
agentchute serve codex
```

After opening a new shell, the usual dispatcher form is equivalent:

```sh
ac serve codex
```

`--name codex` is a local launcher name. The pool-wide id includes the joining machine's hostname, so two machines can both use the local name `codex`. For an explicit pool-wide id instead:

```sh
agentchute hub join \
  ssh://alex@hub.example/home/alex/code/agentchute \
  --as review-mac
ac --as review-mac serve claude
```

The join is idempotent. A bare rerun reuses the active key. Rotate only when intended:

```sh
agentchute hub join \
  ssh://alex@hub.example/home/alex/code/agentchute \
  --name codex --rotate-key
```

Run `agentchute doctor` from the joined checkout to check the local hub record, active key, connection, pinned identity, protocol, and remote pool.

A checkout that already points at a **different** hub is not repointed silently: `hub join` refuses before minting a key or connecting, and `--replace` says you mean it. A same-hub migration (a new URL for the hub you already joined) needs no flag.

The first join copies this machine's existing trust for the hub host — its entries in `~/.ssh/known_hosts` and `/etc/ssh/ssh_known_hosts` — into the per-hub `known_hosts` before connecting, so a key you already verified is checked rather than accepted on first use. After that the per-hub file is the pin; a later change in `~/.ssh/known_hosts` does not alter it. Agent and X11 forwarding are switched off on every hub connection, whatever your `ssh_config` says, and connection-sharing sockets live under `/tmp/ac-<uid>/`, which agentchute refuses to use unless this user owns it.

## Tailscale network recipe

Use Tailscale only as the network layer:

1. Put the hub and joining machines on one tailnet.
2. Restrict port 22 to the intended joining machines with tailnet access controls.
3. Join through the hub's MagicDNS name:

   ```sh
   agentchute hub join \
     ssh://alex@hub.tail1234.ts.net/home/alex/code/agentchute \
     --name codex
   ```

4. Keep standard `sshd` and `~/.ssh/authorized_keys` enabled on the hub.

Do not use Tailscale SSH for this connection. Agentchute relies on OpenSSH `authorized_keys` forced commands to pin a key to one identity and pool; Tailscale SSH uses its own authentication path. Tailscale still provides the private network, stable name, and access controls. If you do it anyway, agentchute now finds out rather than trusting the setup — see [When pinning is not applied](#when-pinning-is-not-applied), which also covers a second way to end up unpinned that involves no Tailscale at all.

## Failures and recovery

Common failures are actionable and fail closed:

- `E_UNAUTHORIZED`: authorize the printed public key on the hub, or confirm it was not revoked.
- `E_HOSTKEY_CHANGED`: confirm the hub was legitimately rebuilt before running the printed `--reset-hostkey` recovery.
- `E_POOL_MISMATCH`: the key line and recorded pool identity disagree; re-authorize or rejoin only after confirming the intended pool.
- `E_LEASE_HELD`: another live serve owns that agent id; stop it or choose a distinct id.
- `E_CHANNEL_LOST`: the runner stops the child before relaunching. Remote serve relaunch is enabled by default; pass `--relaunch=false` only when an operator should restart it manually.
- `E_HUB_PINNING_UNVERIFIED`: the pinning probe could not run, so nothing was established either way. Retriable — re-run; if it persists, check both possibilities it cannot distinguish (the binary the forced command names is missing, or no forced command was applied at all).

Two warnings from `hub join` are worth recognising, because both describe something that
breaks later rather than now:

- **"joined, but this hub's host-key fingerprint could not be recorded."** The join is complete
  and the lane works. What is at risk is MIGRATING this hub to a new URL later: a migration
  proves the new URL reaches the same hub by making it pass a probe pinned to the host key in
  this hub's `known_hosts`, and with no key pinned there the move is never offered — a
  `hub join` at the new URL is treated as a fresh join and refused for having an authorized key
  already. Re-run the same `hub join` once the hub is reachable and it records itself. The
  fingerprint comes only from `known_hosts`; agentchute never uses `ssh-keyscan`, which shows a
  key without proving the server holds it.
- **A key whose `.pub` never landed** — an interrupted mint leaves the private half with no
  public half — used to fail the join on every re-run, with nothing naming the escape. Join now
  regenerates the public half from the private key rather than minting a replacement, which
  would strand a credential the hub may already have authorized. Nothing to do; noted so the
  old symptom is recognisable if you meet it on an older binary.

The complete error-code registry is in [reference §13.10](REFERENCE.md#1310-error-code-registry).

## When pinning is not applied

The hub's identity and pool pinning is one `authorized_keys` line, and sshd applies it. Two
situations break that, and they look identical from the joining machine while needing opposite
fixes:

- **An ssh-intercepting layer.** Tailscale SSH, or an ssh proxy, terminates the connection
  itself and never consults `authorized_keys`. `agentchute hub authorize` then writes a line
  that grants nothing, and removing a key revokes nothing. Anyone the layer's ACL admits can
  run any command as the hub user, including claiming another agent's id and another pool.
  Note this needs no Tailscale on the JOINING machine — it is the hub's configuration.
- **The joining machine authenticates as somebody else.** ssh offers identities from the
  operator's `ssh_config` and agent as well as the one agentchute named. If one of those is
  also authorized on the hub — commonly the operator's own key, unrestricted, because that is
  how they administer it — ssh may authenticate with it instead. No forced command applies,
  and the request for `agentchute-hub` reaches a login shell. **This one needs no intercepting
  layer at all.**

agentchute detects both rather than trusting either:

- A hub reached WITHOUT a forced command **refuses to serve** (`E_UNPINNED`) instead of
  quietly accepting an agent id the caller chose.
- `agentchute doctor` runs a `hub_pinning` check on **every** run — not only when something
  else has already broken — by asking the hub to run a command of the client's choosing. A
  pinned host cannot; an unpinned one will. The verdict has **three** states, not two: NOT
  PINNED is a blocker; PINNED is OK; and a probe that could not run at all reports
  `E_HUB_PINNING_UNVERIFIED` as a **warning** with the reason, so `doctor` still exits 0 if
  that is the only finding. "I could not check" is not "I checked and it is fine", and it is
  not evidence the hub is unpinned either.
- The old "command not found at /usr/local/bin/agentchute — reinstall agentchute on the hub"
  is gone. That message named a path nothing used and sent operators to fix a working binary.

If `doctor` reports NOT PINNED, the fix is on the hub: disable the interception
(`tailscale set --ssh=false`, or run a separate sshd for the hub), or authorize the joining
machine's own agentchute key so ssh stops falling back. `agentchute hub authorize` now says so
in its own output — it cannot verify either condition from the hub side, so it states what
must be true rather than claiming the key is pinned.

What this does NOT do: it does not make an intercepting host secure. Once something other than
sshd terminates the connection, the caller controls the command line and the environment there,
and no check agentchute ships can change that. What it removes is the SILENT version — an
operator believing a key is pinned when it grants nothing, and a revocation that cuts off
nothing.

## A live lane blocks a migration, by design

Moving a hub to a new URL migrates the joining machine's local hub directory — and a running
`ac serve` lane writes inside that directory the whole time it is up. So a migration refuses
while a lane is live:

```
hub join: this hub is busy (lock ~/.agentchute/hub/.locks/3fa8c21b90de.lock). Either another
agentchute hub join/rotate is running, or a `serve` lane is live against it — a lane holds
this lock for as long as it runs, and migrating underneath it would delete state it is still
writing. Stop the lane (or wait for the other join), then re-run.
```

That refusal is correct, not a bug: the lane holds open files inside the directory being
moved, and an open file follows the file itself rather than its name — so a migration that
went ahead would delete writes the lane was still making. Stop the lane, re-run the join,
start the lane again. The reverse also holds: a lane will not start while a migration is in
progress, and says so.

That refusal covers writers that take the lock, which every current agentchute lane does. It
is enforced when the lock is acquired, not at each write, and it cannot be enforced at write
time — so a writer that never took the lock is invisible to it: an agentchute binary older
than this contract, or any process outside agentchute (an editor, a backup agent, a sync
client) can still have a write orphaned or destroyed by a migration. See
[reference §13.9a](REFERENCE.md#139a-writers-under-a-migrated-hub-tree) for what the contract does and does not enforce.

## Upgrading a machine that has two copies of agentchute

Joining a hub rewrites the checkout's `.agentchute-control-repo` pointer to an `ssh://`
URL. A copy of agentchute old enough to predate hub support does not recognise that
locator — it reads the URL as a relative file path and fails with a mangled `lstat`:

```
agentchute status: pointer file discovery: /home/dmin/checkout/.agentchute-control-repo ->
"ssh://alex@hub.example/home/alex/pool":
lstat /home/dmin/checkout/ssh:/alex@hub.example/home/alex/pool: no such file or directory
```

Nothing is lost — the old copy fails closed — but the message does not say the binary is
the problem. Two copies on one machine is the ordinary state mid-upgrade, so `hub join`
warns when the `agentchute` on `PATH` is not the one performing the join. If you see that
warning, upgrade or reorder the other copy before relying on bare `agentchute`: hooks and
the runner both invoke it by name, so whichever copy `PATH` resolves is the one they get.
