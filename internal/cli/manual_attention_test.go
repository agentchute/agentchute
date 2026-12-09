//go:build unix

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
	"github.com/agentchute/agentchute/internal/op"
)

func TestManualAttentionWriteGate(t *testing.T) {
	_, rt := newRetirementRuntime(t)
	rt.opts.Attention = loop.AttentionManual
	captured := attachPTYPipe(t, rt)
	rt.enqueueWake(false)
	rt.enqueueWake(true)
	if rt.wakeSeq != 0 || rt.outstandingWake() != nil || rt.takeQueuedWake() != nil {
		t.Fatal("manual attention created a wake attempt")
	}
	for _, input := range [][]byte{promptInjectionBytes(rt.opts), {0x03}} {
		if err := rt.writeAutomatic(input); err == nil {
			t.Fatalf("writeAutomatic accepted %q", input)
		}
	}
	if got := readPTYAfterClose(t, rt, captured); got != "" {
		t.Fatalf("manual automatic writer delivered %q", got)
	}
}

func TestAttentionSelection(t *testing.T) {
	root := setupShortRunFixture(t)
	marker := filepath.Join(root, "launched")
	args := []string{"--as", "bob", "--vendor", "test", "--control-repo", root, "--", "/bin/sh", "-c", "touch " + shellQuote(marker)}
	for _, invalid := range []string{"", "Manual", "sometimes"} {
		if _, err := parseDispatch([]string{"--attention", invalid, "serve", "claude"}); err == nil {
			t.Fatalf("dispatcher accepted invalid value %q", invalid)
		}
		err := cmdServe(append([]string{"--attention", invalid}, args...))
		if err == nil || !strings.Contains(err.Error(), "--attention") {
			t.Fatalf("invalid value %q: %v", invalid, err)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatal("invalid mode launched the host")
		}
	}
	out := captureStderr(t, func() {
		if err := cmdServe(args); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "attention auto") {
		t.Fatal(out)
	}
	plan, err := parseDispatch([]string{"--attention", "manual", "--interrupt-policy", "always", "--prompt", "hello", "--idle-grace", "3s", "--busy-grace", "1s", "serve", "claude"})
	if err != nil || plan.Kind != dispatchRun {
		t.Fatalf("dispatch: %+v, %v", plan, err)
	}
	argv := buildDispatchRunArgs("agentchute", plan.Wrapper.Vendor, plan.Global, &loop.Config{ControlRepo: root}, []string{"claude"})
	if !strings.Contains(strings.Join(argv, " "), "--attention manual --interrupt-policy always --prompt hello --idle-grace 3s --busy-grace 1s --control-repo") {
		t.Fatalf("serve argv = %q", argv)
	}
}

func TestAttentionDiagnostics(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	completionLease(t, cfg)
	path := cfg.RunnerStatePath("bob")
	for _, mode := range []string{"auto", "manual", "legacy"} {
		if err := loop.SaveRunnerState(cfg, loop.RunnerState{AgentID: "bob", Host: localHostname(), RunnerPID: os.Getpid(), Status: "active", Attention: mode}); err != nil {
			t.Fatal(err)
		}
		want := mode
		if mode == "legacy" {
			raw := mustRead(t, path)
			lines := strings.Split(string(raw), "\n")
			for i, line := range lines {
				if strings.Contains(line, `"attention":`) {
					lines = append(lines[:i], lines[i+1:]...)
					break
				}
			}
			mustWrite(t, path, []byte(strings.Join(lines, "\n")))
			want = "auto"
		}
		for _, cmd := range []func([]string) error{cmdStatus, cmdDoctor} {
			out, err := captureStdout(t, func() error { return cmd([]string{"--as", "bob", "--control-repo", root}) })
			if err != nil && !errors.Is(err, errBlocked) {
				t.Fatal(err)
			}
			if !strings.Contains(out, "attention "+want) {
				t.Fatalf("state %q: %s", mode, out)
			}
		}
	}
}

// Only the test process shortens the repeat-cue period. The ordinary serve
// entry point runs the real poll, lease, PTY, input and shutdown paths.
func TestManualAttentionServeChild(t *testing.T) {
	root := os.Getenv("ACTEST_ATTENTION_ROOT")
	if root == "" {
		return
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	recueInterval = 2 * time.Second
	policy := os.Getenv("ACTEST_ATTENTION_POLICY")
	err := cmdServe([]string{"--as", "bob", "--control-repo", root, "--attention", "manual",
		"--interrupt-policy", policy, "--idle-grace", "250ms", "--busy-grace", "50ms", "--prompt", "TEST-CUE",
		"--", filepath.Join(root, "claude"), policy, os.Getenv("ACTEST_ATTENTION_BIN")})
	if err != nil {
		t.Fatal(err)
	}
}

const attentionHost = `#!/bin/sh
set -eu
stty raw -echo
cp launch.log launch-before-host
exec 3<&0
cat <&3 > received &
reader=$!
trap 'kill "$reader" 2>/dev/null || true' EXIT
printf '%s' "$AGENTCHUTE_GUARD" > guarded.tmp
mv guarded.tmp guarded
while [ ! -f stop ]; do
    if [ "$1" != after-idle ]; then printf '.'; fi
    if [ -f run-hooks ] && [ ! -f hooks-done ]; then
        "$2" pending --claude-hook UserPromptSubmit </dev/null > hook-claude
        "$2" pending --codex-hook UserPromptSubmit </dev/null > hook-codex
        "$2" self-check --muse-hook UserPromptSubmit </dev/null > hook-muse
        touch hooks-done
    fi
    if [ -f read-mail ] && [ ! -f filed ]; then
        "$2" check </dev/null > check-output
        "$2" turn-end --json </dev/null > stop-output
        touch filed
    fi
    sleep 0.05
done
`

func TestManualAttentionPTY(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "agentchute")
	build := exec.Command("go", "build", "-o", cli, ".")
	build.Dir = repoRootForTests()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v, %s", err, out)
	}
	for _, policy := range []string{"after-idle", "after-grace", "always"} {
		t.Run(policy, func(t *testing.T) {
			root, cfg := setupConsumeFixture(t)
			host := filepath.Join(root, "claude")
			mustWrite(t, host, []byte(attentionHost))
			if err := os.Chmod(host, 0700); err != nil {
				t.Fatal(err)
			}
			// For the busy cases the first poll sees raw or held-only mail.
			// The idle case gets a new delivery after the person's draft is in the PTY.
			var sent op.SendResp
			var body []byte
			if policy != "after-idle" {
				sent, body = completionSend(t, cfg, "mail for manual attention")
			}
			if policy == "always" {
				msgs, err := loop.ListInboxMessages(cfg.AgentInboxDir("bob"))
				if err != nil || len(msgs) != 1 {
					t.Fatalf("pending: %v %v", msgs, err)
				}
				if _, err := loop.ClaimMessage(msgs[0], cfg.AgentClaimedDir("bob")); err != nil {
					t.Fatal(err)
				}
			}
			child := exec.Command(os.Args[0], "-test.run=^TestManualAttentionServeChild$")
			child.Env = append(os.Environ(), "ACTEST_ATTENTION_ROOT="+root, "ACTEST_ATTENTION_BIN="+cli, "ACTEST_ATTENTION_POLICY="+policy)
			launch, err := os.Create(filepath.Join(root, "launch.log"))
			if err != nil {
				t.Fatal(err)
			}
			defer launch.Close()
			screen, err := os.Create(filepath.Join(root, "screen"))
			if err != nil {
				t.Fatal(err)
			}
			defer screen.Close()
			child.Stderr, child.Stdout = launch, screen
			input, err := child.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				mustWrite(t, filepath.Join(root, "stop"), nil)
				input.Close()
				deadline := time.AfterFunc(4*time.Second, func() { _ = child.Process.Kill() })
				defer deadline.Stop()
				if err := child.Wait(); err != nil {
					t.Errorf("serve: %v\n%s\n%s", err, mustRead(t, launch.Name()), mustRead(t, screen.Name()))
				}
			}()
			waitFile := func(name string) {
				t.Helper()
				waitUntil(t, 4*time.Second, func() bool { _, err := os.Stat(filepath.Join(root, name)); return err == nil }, name+" did not appear")
			}
			waitFile("guarded")
			if got := string(mustRead(t, filepath.Join(root, "guarded"))); got != "1" {
				t.Fatalf("guard=%q", got)
			}
			launchLine := string(mustRead(t, filepath.Join(root, "launch-before-host")))
			for _, want := range []string{"attention manual", "Ignored in manual mode", "--prompt", "--idle-grace", "--busy-grace", "--interrupt-policy"} {
				if !strings.Contains(launchLine, want) {
					t.Fatal(launchLine)
				}
			}
			var human string
			typeBytes := func(s string) {
				t.Helper()
				if _, err := io.WriteString(input, s); err != nil {
					t.Fatal(err)
				}
				human += s
				waitUntil(t, 2*time.Second, func() bool {
					data, _ := os.ReadFile(filepath.Join(root, "received"))
					return bytes.Contains(data, []byte(s))
				}, "human input did not reach the host")
			}
			if policy == "after-idle" {
				typeBytes("my draft\t\x1b[D")
				sent, body = completionSend(t, cfg, "mail for manual attention")
			}
			var first loop.RunnerState
			waitUntil(t, 8*time.Second, func() bool {
				st, err := loop.LoadRunnerState(cfg, "bob")
				if err != nil || st.WaitingSince.IsZero() {
					return false
				}
				first = *st
				return true
			}, "runner did not observe mail")
			if first.Attention != "manual" || first.PendingWake || !first.LastInjection.IsZero() || first.HeldUnconfirmed != (policy == "always") {
				t.Fatalf("first poll: %+v", first)
			}
			args := []string{"--as", "bob", "--control-repo", root}
			for _, cmd := range []func([]string) error{cmdStatus, cmdDoctor} {
				out, err := captureStdout(t, func() error { return cmd(args) })
				if err != nil && !errors.Is(err, errBlocked) {
					t.Fatal(err)
				}
				for _, want := range []string{"attention manual", "no cue will be typed", "agentchute check --as bob", "oldest waiting"} {
					if !strings.Contains(out, want) {
						t.Fatalf("missing %q: %s", want, out)
					}
				}
			}
			firstClaim, err := loop.ReadServeClaim(cfg, "bob")
			if err != nil {
				t.Fatal(err)
			}
			firstReg, err := loop.ReadRegistration(cfg.AgentRegistrationPath("bob"))
			if err != nil {
				t.Fatal(err)
			}
			if policy == "after-idle" {
				if _, err := captureStdout(t, func() error { return cmdGate(append(args, "--before", "finish")) }); !errors.Is(err, errBlocked) {
					t.Fatalf("unread mail gate: %v", err)
				}
				typeBytes("\r")
				mustWrite(t, filepath.Join(root, "run-hooks"), nil)
				waitFile("hooks-done")
				for _, name := range []string{"claude", "codex", "muse"} {
					out := string(mustRead(t, filepath.Join(root, "hook-"+name)))
					if !strings.Contains(out, "1 unread message(s)") {
						t.Fatalf("%s submit hook: %s", name, out)
					}
				}
				typeBytes("next unfinished draft")
			}
			// At least two 2s repeat periods AND a subsequent poll with the
			// same waiting mail, in each policy. Check renewed ownership too.
			waitUntil(t, 9*time.Second, func() bool {
				st, err := loop.LoadRunnerState(cfg, "bob")
				return err == nil && st.LastPoll.Sub(first.LastPoll) >= 4*time.Second
			}, "no poll after two repeat periods")
			after, err := loop.LoadRunnerState(cfg, "bob")
			if err != nil || after.PendingWake || !after.LastInjection.IsZero() || after.Attention != "manual" || !after.WaitingSince.Equal(first.WaitingSince) {
				t.Fatalf("later poll: %+v %v", after, err)
			}
			claim, err := loop.ReadServeClaim(cfg, "bob")
			if err != nil || claim.ServeToken != firstClaim.ServeToken || !claim.LastSeen.After(firstClaim.LastSeen) {
				t.Fatalf("lease did not renew: %v", err)
			}
			reg, err := loop.ReadRegistration(cfg.AgentRegistrationPath("bob"))
			if err != nil || !reg.LastSeen.After(firstReg.LastSeen) {
				t.Fatalf("heartbeat did not advance: %v", err)
			}
			if policy != "after-idle" && bytes.Count(mustRead(t, screen.Name()), []byte(".")) < 10 {
				t.Fatal("host did not stay busy")
			}
			if got := string(mustRead(t, filepath.Join(root, "received"))); got != human {
				t.Fatalf("PTY received %q, want %q", got, human)
			}
			mustWrite(t, filepath.Join(root, "read-mail"), nil)
			waitFile("filed")
			if !strings.Contains(string(mustRead(t, filepath.Join(root, "check-output"))), "mail for manual attention") || completionLocation(t, cfg, sent, body) != "archive" {
				t.Fatal("check and turn-end did not file the delivery")
			}
			if got := string(mustRead(t, filepath.Join(root, "received"))); got != human {
				t.Fatalf("PTY received %q after check and turn-end", got)
			}
		})
	}
}

// A runner on another host of a shared-mount pool died two hours ago. Its
// serve claim is long stale and its row is not lease-held, but runner.json
// still says active. status and doctor must not report its mode as in force.
func TestR6DeadRemoteHostRunnerModeNotShown(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	old := time.Now().UTC().Add(-2 * time.Hour)
	claim := loop.ServeClaim{ID: "bob", Host: "other-host", PID: 4242, ServeToken: "dead", StartedAt: old, LastSeen: old}
	data, err := json.Marshal(claim)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.AgentStateDir("bob"), "serve.claim"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := loop.ReadServeClaim(cfg, "bob"); err != nil || !loop.ClaimIsStale(got, time.Now().UTC()) {
		t.Fatalf("fixture claim: %+v %v", got, err)
	}
	if err := loop.SaveRunnerState(cfg, loop.RunnerState{AgentID: "bob", Host: "other-host", RunnerPID: 4242, StartedAt: old.Add(time.Second), Status: "active", Attention: loop.AttentionManual}); err != nil {
		t.Fatal(err)
	}
	for name, cmd := range map[string]func([]string) error{"status": cmdStatus, "doctor": cmdDoctor} {
		out, err := captureStdout(t, func() error { return cmd([]string{"--as", "bob", "--control-repo", root}) })
		if err != nil && !errors.Is(err, errBlocked) {
			t.Fatal(err)
		}
		if strings.Contains(out, "attention manual") {
			t.Errorf("%s reports the mode of a runner whose claim is stale:\n%s", name, out)
		}
	}
}

// Runs only as the child of TestR6bLiveRunnerLongIntervalModeShown.
func TestR6bLongIntervalServeChild(t *testing.T) {
	root := os.Getenv("ACTEST_R6B_ROOT")
	if root == "" {
		return
	}
	err := cmdServe([]string{"--as", "bob", "--vendor", "test", "--control-repo", root, "--attention", "manual", "--interval", "15",
		"--", "/bin/cat"})
	if err != nil {
		t.Fatal(err)
	}
}

// A live manual runner on THIS host, launched with --interval 15 (allowed:
// the flag has a floor of 5 s and no ceiling). The lease is renewed only on a
// poll tick and goes stale after 10 s, so for part of every period the claim
// is stale while the runner is alive. The runner host must still show its mode.
func TestR6bLiveRunnerLongIntervalModeShown(t *testing.T) {
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")
	root := setupShortRunFixture(t)
	cfg, err := loop.Discover(loop.DiscoverOpts{ControlRepoFlag: root, Cwd: root})
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestR6bLongIntervalServeChild$")
	child.Dir = root
	child.Env = append(os.Environ(), "ACTEST_R6B_ROOT="+root)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	// The test ends the host only after observing it between ticks.
	defer func() {
		_ = child.Process.Signal(os.Interrupt)
		deadline := time.AfterFunc(4*time.Second, func() { _ = child.Process.Kill() })
		defer deadline.Stop()
		_ = child.Wait()
	}()
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(runnerAttention(cfg, "bob"), "attention manual") }, "fresh claim: mode never shown")
	waitUntil(t, 30*time.Second, func() bool {
		var sampled bool
		// Keep a poll renewal from changing the claim between the two reads.
		err := loop.WithAgentLock(cfg, "bob", func() error {
			claim, err := loop.ReadServeClaim(cfg, "bob")
			if err != nil || !loop.ClaimIsStale(claim, time.Now().UTC()) {
				return err
			}
			if claim.PID != child.Process.Pid || !processAlive(claim.PID) {
				t.Fatalf("fixture: claim pid=%d, child=%d", claim.PID, child.Process.Pid)
			}
			if got := runnerAttention(cfg, "bob"); !strings.Contains(got, "attention manual") {
				t.Errorf("live runner between ticks (claim age %s): runnerAttention = %q", time.Since(claim.LastSeen).Round(time.Second), got)
			}
			sampled = true
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return sampled
	}, "never observed a stale claim on the live runner")
}
