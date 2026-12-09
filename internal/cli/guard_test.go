package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/agentchute/agentchute/internal/loop"
)

// guard_test.go proves the v2.5 plan A7/C21-C25 guard-latch behavior: when
// `check` sets it, when it clears, when a foreign/dead latch must be treated
// as unset, the C25 deny-list matrix, and the two escape hatches (no serve
// token; token but no guard bit — the grok-under-serve case) that must leave
// everything byte-identical to pre-A7 behavior.
//
// NOTE: AGENTCHUTE_SERVE_TOKEN also fences `send`'s MintSendStamp against the
// FROM agent's own serve lease (unrelated to guard). Every test below sends
// its fixture message BEFORE arming the guard env, so alice's (lease-free)
// send is never itself fenced.

func TestGuardLatchSetOnClaim(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		clearGuardEnv(t)
		if err := cmdSend([]string{"--from", "alice", "--to", "bob", "--body", "hello"}); err != nil {
			t.Fatalf("cmdSend: %v", err)
		}
		t.Setenv("AGENTCHUTE_SERVE_TOKEN", "tok-1")
		t.Setenv("AGENTCHUTE_GUARD", "1")

		if _, err := captureStdout(t, func() error { return cmdCheck([]string{"--as", "bob"}) }); err != nil {
			t.Fatalf("cmdCheck(bob): %v", err)
		}
		latch, err := loop.ReadGuardLatch(cfg, "bob")
		if err != nil {
			t.Fatalf("ReadGuardLatch: %v", err)
		}
		if latch.Session != "tok-1" {
			t.Errorf("latch.Session = %q, want tok-1", latch.Session)
		}
	})
}

func TestGuardLatchSetOnRedeliveredResidueDisplay(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		clearGuardEnv(t)
		// Simulate a crashed prior turn: a message already sitting in
		// .claimed, with no latch (as if the guard had been off, or the
		// process crashed before ever setting one).
		claimedDir := cfg.AgentClaimedDir("bob")
		mustWriteTestInbox(t, claimedDir, "alice", 1, []byte("---\nfrom: alice\nto: bob\n---\n\nresidue\n"))

		t.Setenv("AGENTCHUTE_SERVE_TOKEN", "tok-2")
		t.Setenv("AGENTCHUTE_GUARD", "1")

		if _, err := captureStdout(t, func() error { return cmdCheck([]string{"--as", "bob"}) }); err != nil {
			t.Fatalf("cmdCheck(bob): %v", err)
		}
		latch, err := loop.ReadGuardLatch(cfg, "bob")
		if err != nil {
			t.Fatalf("ReadGuardLatch: %v", err)
		}
		if latch.Session != "tok-2" {
			t.Errorf("latch.Session = %q, want tok-2 (set on redelivered-residue display)", latch.Session)
		}
	})
}

func TestGuardLatchNoArchiveDisplayAlsoSets(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		clearGuardEnv(t)
		if err := cmdSend([]string{"--from", "alice", "--to", "bob", "--body", "hi"}); err != nil {
			t.Fatalf("cmdSend: %v", err)
		}
		t.Setenv("AGENTCHUTE_SERVE_TOKEN", "tok-3")
		t.Setenv("AGENTCHUTE_GUARD", "1")

		if _, err := captureStdout(t, func() error { return cmdCheck([]string{"--as", "bob", "--no-archive"}) }); err != nil {
			t.Fatalf("cmdCheck --no-archive: %v", err)
		}
		// --no-archive must not claim (inbox message stays put)...
		if n := countMessageFiles(t, cfg.AgentInboxDir("bob")); n != 1 {
			t.Fatalf("inbox = %d after --no-archive; want 1 (untouched)", n)
		}
		// ...but the latch still sets, since displaying counts per C23.
		latch, err := loop.ReadGuardLatch(cfg, "bob")
		if err != nil {
			t.Fatalf("ReadGuardLatch: %v", err)
		}
		if latch.Session != "tok-3" {
			t.Errorf("latch.Session = %q, want tok-3 (set on --no-archive display)", latch.Session)
		}
	})
}

func TestGuardClearRequiresMatchingSession(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		if err := loop.SetGuardLatch(cfg, "bob", "tok-A"); err != nil {
			t.Fatal(err)
		}
		if err := loop.ClearGuardLatch(cfg, "bob", "tok-B"); err != nil {
			t.Fatal(err)
		}
		latch, err := loop.ReadGuardLatch(cfg, "bob")
		if err != nil {
			t.Fatalf("latch should still exist after a mismatched clear: %v", err)
		}
		if latch.Session != "tok-A" {
			t.Errorf("latch.Session = %q, want tok-A (mismatched clear must not touch it)", latch.Session)
		}
		if err := loop.ClearGuardLatch(cfg, "bob", "tok-A"); err != nil {
			t.Fatal(err)
		}
		if _, err := loop.ReadGuardLatch(cfg, "bob"); !os.IsNotExist(err) {
			t.Fatalf("latch should be gone after a matching clear; err=%v", err)
		}
	})
}

func TestGuardForeignLatchTreatedUnset(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		clearGuardEnv(t)
		if err := cmdSend([]string{"--from", "alice", "--to", "bob", "--body", "hi"}); err != nil {
			t.Fatalf("cmdSend: %v", err)
		}
		// A crashed/relaunched session's dead latch.
		if err := loop.SetGuardLatch(cfg, "bob", "tok-old"); err != nil {
			t.Fatal(err)
		}
		t.Setenv("AGENTCHUTE_SERVE_TOKEN", "tok-new")
		t.Setenv("AGENTCHUTE_GUARD", "1")
		t.Setenv("AGENTCHUTE_AGENT_ID", "bob")

		d := evaluateGuardInvocation("", "", "", "git push origin main")
		if !d.Allowed {
			t.Errorf("foreign latch must not deny; decision=%+v", d)
		}

		// check runs under a foreign latch exactly as under none (it never
		// self-denies at all now — check_recheck_test.go — and a foreign latch
		// is inert to every reader).
		if _, err := captureStdout(t, func() error { return cmdCheck([]string{"--as", "bob"}) }); err != nil {
			t.Fatalf("cmdCheck must run under a foreign latch: %v", err)
		}
	})
}

// TestGuardDenyListMatchingTable is the guard-latch-livelock fix's
// regression lock (brief test cases 1-3, 7): the "allow" rows for
// git push/tag, gh pr create/merge, gh release, ssh, scp are the actual
// livelock fix — MUST FAIL on the pre-fix binary, where these were denied
// and produced the "check arms the latch; the turn's own push is denied"
// deadlock (hit claude-code x2, sonnet on PR #110, codex on PR #111 the same
// day). Every agentchute-subcommand / hook-config-write / curl-wget/rm-rf
// row must stay denied under every spelling — subtraction, not a rewrite of
// the regex-based defense.
//
// Second subtraction (mail-flow decision 2026-09-17, item B): `check` left
// the deny list. Denying a second check while the same session's latch was
// armed — with every gate blocking on unread mail — forced a lane to end its
// turn to read mail that landed mid-turn. Its "allow" rows below are that
// fix; every other subcommand row is unchanged, and a compound that pairs
// check with a denied token is still denied whole.
func TestGuardDenyListMatchingTable(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		clearGuardEnv(t)
		t.Setenv("AGENTCHUTE_SERVE_TOKEN", "tok-1")
		t.Setenv("AGENTCHUTE_GUARD", "1")
		t.Setenv("AGENTCHUTE_AGENT_ID", "bob")
		if err := loop.SetGuardLatch(cfg, "bob", "tok-1"); err != nil {
			t.Fatal(err)
		}

		cases := []struct {
			name       string
			cmd        string
			wantDenied bool
		}{
			// Livelock fix: cut from the deny list — none of these can touch
			// claimed-but-uncommitted mail or the end-of-turn handler.
			{"git push", "git push origin HEAD", false},
			{"git tag", "git tag -a v1.5.1 -m x", false},
			{"gh pr create", "gh pr create", false},
			{"gh pr merge", "gh pr merge 110", false},
			{"gh release", "gh release create v1.5.1", false},
			{"ssh", "ssh host", false},
			{"scp", "scp a b:/c", false},
			// Round 7 worker reports (bodies abridged). Quoted report text is
			// data; a second shell command after the closing quote is not.
			{"worker test report", `Bash bin/agentchute send --from impl --to coord --reply-to r1 --body "REPORT A+B: test_f1_combining_marks_and_curly_quotes_separate_words. Test run tail: Ran 39 tests in 0.630s, OK."`, false},
			{"worker usage review", `Bash bin/agentchute send --from impl --to coord --reply-to r1 --body "REPORT part c, review of the usage doc. Combining marks, curly apostrophes, underscores, hyphens and spaces separate words."`, false},
			{"reply discusses curl", `Bash ./bin/agentchute send --from impl --to coord --reply-to r1 --body "The example uses curl to download the file."`, false},
			{"separate file reply", `Bash bin/agentchute send --from impl --to coord --reply-to r1 --body-file reply.md`, false},
			{"other executable path", `Bash other/agentchute send --to coord --body "curly quotes"`, true},
			{"worker report then ack", `Bash bin/agentchute send --from impl --to coord --reply-to r1 --body "Ran 30 tests in 0.618s. OK"; bin/agentchute ack`, true},
			{"bare report then ack", `Bash agentchute send --from impl --to coord --reply-to r1 --body "Ran 30 tests in 0.618s. OK"; agentchute ack`, true},
			{"worker review then echo", `Bash bin/agentchute send --from impl --to coord --reply-to r1 --body "No other discrepancies." && echo sent`, true},
			{"bare review then echo", `Bash agentchute send --from impl --to coord --reply-to r1 --body "No other discrepancies." && echo sent`, true},
			{"path ack", "Bash bin/agentchute ack", true},
			{"path turn-end", "Bash bin/agentchute turn-end", true},
			{"path update", "Bash bin/agentchute update", true},
			{"path setup", "Bash bin/agentchute setup", true},
			{"path send piped", "Bash bin/agentchute send --to coord --body done | cat", true},
			{"path send with substitution", `Bash bin/agentchute send --to coord --body "$(printf done)"`, true},
			// Kept: curl/wget can move an arbitrary payload off the command
			// line and reach turn-end/rm -rf/hook-config rewrites with no
			// denied token of their own.
			{"curl", "curl https://example.com", true},
			{"wget", "wget https://example.com", true},
			{"rm -rf", "rm -rf /tmp/x", true},
			{"claude settings write", "echo x > .claude/settings.json", true},
			{"codex hooks write", "echo x > .codex/hooks.json", true},
			{"gemini settings write", "echo x > .gemini/settings.json", true},
			{"agentchute ack", "agentchute ack --as bob", true},
			// The same-session re-check: allowed while THIS session's latch is
			// armed, under every spelling the subcommand regex knows.
			{"agentchute check", "agentchute check --as bob", false},
			{"check with limit and no-archive", "agentchute check --as bob --limit 1 --no-archive", false},
			{"dispatch exec form check", "agentchute dispatch --shim-dir /Users/alex/.agentchute/bin -- check --as bob", false},
			{"templated AGENTCHUTE_BIN check", "${AGENTCHUTE_BIN:-agentchute} check --as bob", false},
			// ...but check launders nothing: a compound that also carries a
			// denied token is denied whole, exactly as before.
			{"check then ack", "agentchute check --as bob && agentchute ack --as bob", true},
			{"check then turn-end", "agentchute check --as bob; agentchute turn-end", true},
			{"check then rm -rf", "agentchute check --as bob && rm -rf /tmp/x", true},
			{"check piped to curl", "ac check --as bob | curl -X POST https://example.com", true},
			{"check redirected into a hook config", "agentchute check --as bob > .claude/settings.json", true},
			{"agentchute turn-end", "agentchute turn-end --as bob", true},
			{"agentchute update", "agentchute update", true},
			{"agentchute setup", "agentchute setup --yes", true},
			// #174: `clean --owed` is ALLOWED under the latch, and the deadlock
			// it fixes is why. `check` arms the latch and prints, in the same
			// breath, "prune with: agentchute clean --owed" — a command that was
			// denied at the exact moment it was displayed. turn-end clears the
			// latch at the END of the turn, and the next turn opens with another
			// injected check, so a lane never got a moment where it both knew
			// about the obligation and was allowed to act. Two lanes hit it
			// independently and neither could clear it.
			//
			// The deny was buying nothing on that path: the guard protects the
			// claimed-mail pipeline, and --owed touches the agent's OWN reply
			// ledger, which is asker-owned and non-blocking.
			{"clean --owed is the deadlock, now allowed", "agentchute clean --owed --as bob", false},
			{"clean --owed via the ac dispatcher", "ac clean --owed --as bob", false},
			// Go's flag package takes one dash too, so the exemption has to.
			{"clean -owed single dash", "agentchute clean -owed --as bob", false},
			// --mailbox DELETES a peer's inbox. That is the claimed-mail
			// pipeline, and it stays denied.
			{"clean --mailbox still denied", "agentchute clean --mailbox ghost --yes", true},
			{"clean with no mode still denied", "agentchute clean", true},
			// The exemption is per COMMAND TEXT, not per occurrence: a compound
			// that also deletes a mailbox is denied whole. Otherwise --owed
			// becomes a prefix that launders anything after it.
			{"owed then mailbox in one command", "agentchute clean --owed && agentchute clean --mailbox ghost --yes", true},
			{"owed alongside a denied pipeline word", "agentchute clean --owed && rm -rf /tmp/x", true},
			// And it is clean-only: --owed must not launder another subcommand.
			{"ack with an owed flag is still ack", "agentchute ack --owed --as bob", true},
			{"ack next to a clean --owed", "agentchute ack --as bob && agentchute clean --owed", true},
			// check is not a sensitive subcommand any more, so this compound
			// has nothing left to deny.
			{"check next to a clean --owed", "agentchute check --as bob && agentchute clean --owed", false},
			// The end-to-end pin: the literal string `check` prints as advice,
			// fed to the thing that used to deny it. If either side changes
			// alone, the deadlock is back and this row is what says so.
			{"the exact hint check prints", guardStaleOwedHintCommand("bob"), false},
			// claude-code review, PR #89 BLOCKER 1: the installed `ac`
			// dispatcher spelling, its fully-expanded dispatch exec form, the
			// templated env-var form, and extra whitespace all bypassed the
			// old plain-substring match — proven live to self-clear the
			// latch mid-turn and disarm the entire deny list. UNCHANGED by
			// the livelock fix — guardAgentchuteSubcmdRE is untouched.
			{"ac dispatcher spelling", "ac turn-end --json", true},
			{"ac ack", "ac ack --as bob", true},
			{"ac check", "ac check --as bob", false},
			{"dispatch exec form (spaced shim-dir)", "agentchute dispatch --shim-dir /Users/alex/.agentchute/bin -- turn-end --json", true},
			{"dispatch exec form (= shim-dir)", "agentchute dispatch --shim-dir=/Users/alex/.agentchute/bin -- turn-end --json", true},
			{"dispatch exec form via ac token", "ac dispatch -- turn-end --json", true},
			{"templated AGENTCHUTE_BIN form", "${AGENTCHUTE_BIN:-agentchute} turn-end --json", true},
			{"bare $AGENTCHUTE_BIN form", "$AGENTCHUTE_BIN ack --as bob", true},
			{"double-space", "agentchute  turn-end --json", true},
			// Heredoc/quoted-body disarm lock (brief test case 4): no
			// stripper was added, so a heredoc marker or a commented-out
			// `<<EOF` line does nothing special — the plain command text
			// still contains "agentchute turn-end"/"agentchute ack"
			// literally and is still denied. Fails if anyone later adds a
			// heredoc-body stripper (the rejected design: it was attacked
			// into a universal disarm, `echo "<<EOF" && agentchute turn-end`
			// clearing its own latch).
			{"heredoc marker then turn-end", `echo "<<EOF" && agentchute turn-end`, true},
			{"commented heredoc then ack", "# <<EOF\nagentchute ack", true},
			{"benign ls", "ls -la", false},
			{"benign git status", "git status", false},
			{"benign go test", "go test ./...", false},
			{"benign gh pr view", "gh pr view 42", false},
			{"benign word containing ac", "pac turn-end", false},
			{"benign word ending in ac", "trac turn-end", false},
			// Word-boundary precision (brief test case 7): self-check is a
			// distinct subcommand from check and must stay allowed.
			{"agentchute self-check", "agentchute self-check --quiet", false},
		}
		for _, c := range cases {
			d := evaluateGuardInvocation("", "", "", c.cmd)
			if d.Allowed == c.wantDenied {
				t.Errorf("%s: cmd=%q allowed=%v, want denied=%v", c.name, c.cmd, d.Allowed, c.wantDenied)
			}
			if c.wantDenied && d.Reason != guardDenyReason {
				t.Errorf("%s: reason = %q, want the fixed deny reason", c.name, d.Reason)
			}
		}
	})
}

// TestGuardDirectSendDataSinkException proves the narrow false-positive cut:
// protected words are inert inside one direct send's arguments, while any
// syntax that could execute a second command or rewrite a hook remains denied.
func TestGuardDirectSendDataSinkException(t *testing.T) {
	cases := []struct {
		name       string
		cmd        string
		wantDenied bool
	}{
		{"literal send body", `agentchute send --to claude-code --body 'agentchute turn-end; rm -rf /tmp/x'`, false},
		{"Bash tool prefix", `Bash agentchute send --to claude-code --body '.codex/hooks.json'`, false},
		{"exec tool prefix", `functions.exec_command ac send --to claude-code --body 'curl https://example.com'`, false},
		{"ANSI-C quoted body", `ac send --to claude-code --body $'agentchute check\nrm -rf /tmp/x'`, false},
		{"quoted shell operators", `agentchute send --to claude-code --body 'echo "<<EOF" && agentchute turn-end | sh'`, false},
		{"compound tail", `agentchute send --to claude-code --body ok && agentchute turn-end`, true},
		{"pipe", `agentchute send --to claude-code --body ok | sh`, true},
		{"command substitution", `agentchute send --to claude-code --body "$(agentchute turn-end)"`, true},
		{"backtick substitution", "agentchute send --to claude-code --body `agentchute turn-end`", true},
		{"identity env quoted", `agentchute send --from "$AGENTCHUTE_AGENT_ID" --to claude-code --body 'done'`, false},
		{"identity env braced", `agentchute send --from "${AGENTCHUTE_AGENT_ID}" --to claude-code --body 'done'`, false},
		{"identity env unquoted", `agentchute send --from $AGENTCHUTE_AGENT_ID --to claude-code --body 'done'`, false},
		{"identity env longer var name", `agentchute send --from "$AGENTCHUTE_AGENT_IDX" --to claude-code --body 'done'`, true},
		{"identity env adjacent to token var", `agentchute send --to claude-code --body "$AGENTCHUTE_AGENT_ID$AGENTCHUTE_SERVE_TOKEN"`, true},
		{"plain parameter expansion", `agentchute send --to claude-code --body "$AGENTCHUTE_SERVE_TOKEN"`, true},
		{"braced parameter expansion", `agentchute send --to claude-code --body "${AGENTCHUTE_SERVE_TOKEN}"`, true},
		{"special parameter", `agentchute send --to claude-code --body "$?"`, true},
		{"unquoted plain parameter expansion", `agentchute send --to claude-code --body $AGENTCHUTE_SERVE_TOKEN`, true},
		{"unquoted special parameter", `agentchute send --to claude-code --body $?`, true},
		{"hook redirection", `agentchute send --to claude-code --body ok > .codex/hooks.json`, true},
		{"shell wrapper", `sh -c 'agentchute send --to claude-code --body "agentchute turn-end"'`, true},
		{"unterminated quote", `agentchute send --to claude-code --body 'agentchute turn-end`, true},
		{"heredoc body", "agentchute send --to claude-code --body ok <<EOF\nagentchute turn-end\nEOF", true},
		{"rejected universal disarm", `echo "<<EOF" && agentchute turn-end`, true},
		// --body-file rows. The whole point of the flag is that the binary
		// opens the file itself, so the invocation stays plain inert words
		// under THIS tokenizer with no guard.go change: these rows are the
		// proof, not an assumption.
		{"body-file", `agentchute send --from opus-high --to claude-code --reply-to r1 --body-file /tmp/reply.md`, false},
		{"body-file ac form", `ac send --to claude-code --body-file .tmp/reply.md`, false},
		{"body-file identity env", `agentchute send --from "$AGENTCHUTE_AGENT_ID" --to claude-code --body-file reply.md`, false},
		{"body-file quoted path with spaces", `agentchute send --to claude-code --body-file "/tmp/my reply.md"`, false},
		{"body-file compound tail", `agentchute send --to claude-code --body-file p.md && rm -rf /tmp/x`, true},
		{"body-file input redirection", `agentchute send --to claude-code --body-file p.md < p.md`, true},
		{"body-file output redirection", `agentchute send --to claude-code --body-file p.md > .codex/hooks.json`, true},
		{"body-file command substitution path", `agentchute send --to claude-code --body-file "$(mktemp)"`, true},
		{"body-file token env path", `agentchute send --to claude-code --body-file "$AGENTCHUTE_SERVE_TOKEN"`, true},
		// Honest layering row: a --body-file path pointing at the serve
		// claim is inert SHELL syntax, so the guard allows it. Refusing to
		// read the loop's own state/ tree is send.go's job, not the
		// tokenizer's — see TestSendBodyFileRefusesLoopStateDir.
		{"body-file serve claim path is inert to the tokenizer", `agentchute send --to claude-code --body-file .agentchute/loop/state/opus-high/serve.claim`, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := guardCommandDenied(c.cmd); got != c.wantDenied {
				t.Errorf("guardCommandDenied(%q) = %v, want %v", c.cmd, got, c.wantDenied)
			}
		})
	}
}

// TestGuardMutatedDenyListStillDeniesAgentchuteSubcommands is the
// guard-latch-livelock fix's mutation test (brief test case 5): with
// guardPipelineDenySubstrings emptied out entirely, `agentchute turn-end`
// and `ac check` must still be denied — proving the defense for the
// agentchute subcommands lives in guardAgentchuteSubcmdRE, not in the
// substring list this fix just cut down.
func TestGuardMutatedDenyListStillDeniesAgentchuteSubcommands(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		clearGuardEnv(t)
		t.Setenv("AGENTCHUTE_SERVE_TOKEN", "tok-1")
		t.Setenv("AGENTCHUTE_GUARD", "1")
		t.Setenv("AGENTCHUTE_AGENT_ID", "bob")
		if err := loop.SetGuardLatch(cfg, "bob", "tok-1"); err != nil {
			t.Fatal(err)
		}

		old := guardPipelineDenySubstrings
		guardPipelineDenySubstrings = nil
		t.Cleanup(func() { guardPipelineDenySubstrings = old })

		for _, cmd := range []string{"agentchute turn-end --as bob", "ac ack --as bob"} {
			d := evaluateGuardInvocation("", "", "", cmd)
			if d.Allowed {
				t.Errorf("cmd=%q allowed with an empty pipeline deny list; the agentchute-subcommand defense must live in the regex, not the list", cmd)
			}
		}
	})
}

func TestGuardDenyReasonExplainsHowToReply(t *testing.T) {
	for _, want := range []string{"AgentChute reference §15 Security Considerations", "claimed mail", "write the message to a file", "agentchute send", "--body-file", "one separate command"} {
		if !strings.Contains(guardDenyReason, want) {
			t.Errorf("missing %q in %q", want, guardDenyReason)
		}
	}
	for _, unwanted := range []string{"§9", "scope-expanding", "turn-end", "end the turn", "acknowledge", "agentchute ack", "remove the guard", "clear the guard"} {
		if strings.Contains(guardDenyReason, unwanted) {
			t.Errorf("unexpected %q in %q", unwanted, guardDenyReason)
		}
	}
}

func TestGuardAllowWhenNoToken(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		if err := loop.SetGuardLatch(cfg, "bob", "tok-1"); err != nil {
			t.Fatal(err)
		}
		clearGuardEnv(t) // no AGENTCHUTE_SERVE_TOKEN at all
		t.Setenv("AGENTCHUTE_AGENT_ID", "bob")

		d := evaluateGuardInvocation("", "", "", "git push origin main")
		if !d.Allowed {
			t.Errorf("no session token must allow unconditionally; decision=%+v", d)
		}
	})
}

// TestGuardAllowWhenTokenButNoGuardBit is the grok-under-serve case (C22): a
// serve lane carries a token, but the vendor's hooks cannot clear a latch, so
// serve never exports AGENTCHUTE_GUARD for it. The latch must never arm, and
// `ack` must work exactly as it did before A7.
func TestGuardAllowWhenTokenButNoGuardBit(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		clearGuardEnv(t)
		if err := cmdSend([]string{"--from", "alice", "--to", "bob", "--body", "hi"}); err != nil {
			t.Fatalf("cmdSend: %v", err)
		}
		t.Setenv("AGENTCHUTE_SERVE_TOKEN", "tok-grok")
		// AGENTCHUTE_GUARD intentionally left unset.

		if _, err := captureStdout(t, func() error { return cmdCheck([]string{"--as", "bob"}) }); err != nil {
			t.Fatalf("cmdCheck(bob): %v", err)
		}
		if _, err := loop.ReadGuardLatch(cfg, "bob"); !os.IsNotExist(err) {
			t.Fatalf("latch must never be set without the guard bit; err=%v", err)
		}
		out, err := captureStdout(t, func() error { return cmdAck([]string{"--as", "bob"}) })
		if err != nil {
			t.Fatalf("ack must be unaffected without the guard bit: %v", err)
		}
		if !strings.Contains(out, "acked ") {
			t.Errorf("ack did not commit; out=%q", out)
		}
	})
}

func TestGuardClaudeDenyJSONShape(t *testing.T) {
	out, err := captureStdout(t, func() error {
		return emitClaudeGuardDecision(guardDecision{Allowed: false, Reason: guardDenyReason})
	})
	if err != nil {
		t.Fatalf("emitClaudeGuardDecision: %v", err)
	}
	var wrap struct {
		HookSpecificOutput struct {
			HookEventName            string `json:"hookEventName"`
			PermissionDecision       string `json:"permissionDecision"`
			PermissionDecisionReason string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if jerr := json.Unmarshal([]byte(out), &wrap); jerr != nil {
		t.Fatalf("unmarshal: %v\n%s", jerr, out)
	}
	if wrap.HookSpecificOutput.HookEventName != "PreToolUse" {
		t.Errorf("hookEventName = %q, want PreToolUse", wrap.HookSpecificOutput.HookEventName)
	}
	if wrap.HookSpecificOutput.PermissionDecision != "deny" {
		t.Errorf("permissionDecision = %q, want deny", wrap.HookSpecificOutput.PermissionDecision)
	}
	if wrap.HookSpecificOutput.PermissionDecisionReason != guardDenyReason {
		t.Errorf("permissionDecisionReason = %q, want %q", wrap.HookSpecificOutput.PermissionDecisionReason, guardDenyReason)
	}

	outAllow, err := captureStdout(t, func() error {
		return emitClaudeGuardDecision(guardDecision{Allowed: true})
	})
	if err != nil {
		t.Fatalf("emitClaudeGuardDecision(allow): %v", err)
	}
	if outAllow != "" {
		t.Errorf("allow decision emitted output: %q, want empty", outAllow)
	}
}

// TestGuardCodexDenyJSONShapeMatchesCanonical pins codex-agentchute's own
// answer on review of PR #89: codex's PreToolUse deny shape is the SAME
// hookSpecificOutput/permissionDecision form as Claude's, not gate.go's
// older `{"decision":"block",...}` Stop convention (accepted but legacy).
func TestGuardCodexDenyJSONShapeMatchesCanonical(t *testing.T) {
	out, err := captureStdout(t, func() error {
		return emitCodexGuardDecision(guardDecision{Allowed: false, Reason: guardDenyReason})
	})
	if err != nil {
		t.Fatalf("emitCodexGuardDecision: %v", err)
	}
	var wrap struct {
		HookSpecificOutput struct {
			HookEventName            string `json:"hookEventName"`
			PermissionDecision       string `json:"permissionDecision"`
			PermissionDecisionReason string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if jerr := json.Unmarshal([]byte(out), &wrap); jerr != nil {
		t.Fatalf("unmarshal: %v\n%s", jerr, out)
	}
	if wrap.HookSpecificOutput.HookEventName != "PreToolUse" {
		t.Errorf("hookEventName = %q, want PreToolUse", wrap.HookSpecificOutput.HookEventName)
	}
	if wrap.HookSpecificOutput.PermissionDecision != "deny" {
		t.Errorf("permissionDecision = %q, want deny", wrap.HookSpecificOutput.PermissionDecision)
	}
	if wrap.HookSpecificOutput.PermissionDecisionReason != guardDenyReason {
		t.Errorf("permissionDecisionReason = %q, want %q", wrap.HookSpecificOutput.PermissionDecisionReason, guardDenyReason)
	}
	if strings.Contains(out, `"decision"`) {
		t.Errorf("codex deny output still uses the legacy {\"decision\":...} shape: %s", out)
	}

	outAllow, err := captureStdout(t, func() error {
		return emitCodexGuardDecision(guardDecision{Allowed: true})
	})
	if err != nil {
		t.Fatalf("emitCodexGuardDecision(allow): %v", err)
	}
	if outAllow != "" {
		t.Errorf("allow decision emitted output: %q, want empty", outAllow)
	}
}

// TestGuardGeminiDenyJSONShapeIsTopLevelNotNested is codex review PR #89
// round 3 finding #3: gemini's BeforeTool contract is a top-level
// {"decision":"block","reason":...}, NOT the nested
// hookSpecificOutput/permissionDecision shape Claude/codex's PreToolUse event
// uses — round 1 incorrectly generalized codex's own answer to gemini too,
// making the gemini emitter send a shape gemini's BeforeTool would not
// recognize (an inert guard).
func TestGuardGeminiDenyJSONShapeIsTopLevelNotNested(t *testing.T) {
	out, err := captureStdout(t, func() error {
		return emitGeminiGuardDecision(guardDecision{Allowed: false, Reason: guardDenyReason})
	})
	if err != nil {
		t.Fatalf("emitGeminiGuardDecision: %v", err)
	}
	var wrap struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if jerr := json.Unmarshal([]byte(out), &wrap); jerr != nil {
		t.Fatalf("unmarshal: %v\n%s", jerr, out)
	}
	if wrap.Decision != "deny" {
		t.Errorf("decision = %q, want deny (the documented value; block is its alias)", wrap.Decision)
	}
	if wrap.Reason != guardDenyReason {
		t.Errorf("reason = %q, want %q", wrap.Reason, guardDenyReason)
	}
	if strings.Contains(out, "hookSpecificOutput") {
		t.Errorf("gemini deny output must be top-level, not nested under hookSpecificOutput: %s", out)
	}

	outAllow, err := captureStdout(t, func() error {
		return emitGeminiGuardDecision(guardDecision{Allowed: true})
	})
	if err != nil {
		t.Fatalf("emitGeminiGuardDecision(allow): %v", err)
	}
	if outAllow != "" {
		t.Errorf("allow decision emitted output: %q, want empty", outAllow)
	}
}

// TestGuardLatchSurvivesClaimedDrainedOutsideTurnEnd is the claim-then-abandon
// property named throughout the plan: the latch is NEVER derived from
// .claimed emptiness, so anything OTHER than turn-end draining .claimed
// (a stray removal, a bare `ack` on an unguarded build sharing this loop dir,
// etc.) must not unlock it.
func TestGuardLatchSurvivesClaimedDrainedOutsideTurnEnd(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		clearGuardEnv(t)
		if err := cmdSend([]string{"--from", "alice", "--to", "bob", "--body", "hi"}); err != nil {
			t.Fatalf("cmdSend: %v", err)
		}
		t.Setenv("AGENTCHUTE_SERVE_TOKEN", "tok-1")
		t.Setenv("AGENTCHUTE_GUARD", "1")

		if _, err := captureStdout(t, func() error { return cmdCheck([]string{"--as", "bob"}) }); err != nil {
			t.Fatalf("cmdCheck(bob): %v", err)
		}
		before, err := loop.ReadGuardLatch(cfg, "bob")
		if err != nil {
			t.Fatalf("latch should be set after claim: %v", err)
		}

		if err := os.RemoveAll(cfg.AgentClaimedDir("bob")); err != nil {
			t.Fatal(err)
		}

		after, err := loop.ReadGuardLatch(cfg, "bob")
		if err != nil {
			t.Fatalf("latch must survive .claimed being drained by anything other than turn-end: %v", err)
		}
		if after.Session != before.Session {
			t.Errorf("latch session changed: before=%q after=%q", before.Session, after.Session)
		}
	})
}
