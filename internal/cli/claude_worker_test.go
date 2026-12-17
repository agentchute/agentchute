//go:build darwin || linux

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

func TestClaudeWorkerIdentity(t *testing.T) {
	if !orderedBirths(1, 2, 3) || orderedBirths(0, 2, 3) || orderedBirths(1, 1, 2) || orderedBirths(1, 2, 2) {
		t.Fatal("births must be known and strictly ordered")
	}
	foreground := runnerPath{attached: true, parents: []int{11, 12}}
	wrapped := runnerPath{attached: true, parents: []int{11, 12, 13}} // CLI → foreground Claude → script → runner
	if !wrapped.claudeLauncher(11) {
		t.Fatal("a non-exec wrapper is indistinguishable from a worker host")
	}
	nested := runnerPath{orphan: true, parents: []int{21, 22, 23, 1}}
	if foreground.claudeLauncher(11) || nested.claudeLauncher(23) {
		t.Fatal("foreground or remote ancestor qualified as launcher")
	}
}

func TestClaudeShell(t *testing.T) {
	for _, argv := range [][]string{{"/bin/zsh", "-c", "cmd"}, {"zsh", "-fc", "cmd"}, {"sh", "-c", "cmd"}, {"bash", "-e", "-c", "cmd"}, {"dash", "-c", "cmd"}} {
		if !commandShell(argv) {
			t.Errorf("refused %q", argv)
		}
	}
	for _, argv := range [][]string{nil, {"zsh", "-ic", "cmd"}, {"sh", "-i", "-c", "cmd"}, {"bash", "-c"}, {"sh", "script", "-c"}, {"daemon", "-c", "cmd"}} {
		if commandShell(argv) {
			t.Errorf("accepted %q", argv)
		}
	}
}

// The test holds the real lease. A short-lived supervisor launches a worker
// which calls Stop, loses its supervisor and invokes the CLI again.
func TestClaudeWorkerContinuity(t *testing.T) {
	for _, name := range []string{"claude", "claude-code"} {
		t.Run(name, func(t *testing.T) { testWorkerContinuity(t, name) })
	}
}

func testWorkerContinuity(t *testing.T, wrapper string) {
	root, cfg := setupConsumeFixture(t)
	lease := completionLease(t, cfg)
	defer loop.ReleaseLease(lease)
	opts := runnerOptions{AgentID: "bob", Vendor: "anthropic", WrapperArgs: []string{wrapper}, Guarded: true}
	cleanup := startClaudeRecord(cfg, opts, lease.Token)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// Allow a full /proc birth tick between the runner, worker and Stop.
	const worker = `
        export TEST_WORKER=$$
        sleep .04
        CLAUDE_WORKER_TEST_PHASE=bind "$BIN" -test.run '^TestClaudeWorkerPhase$' || exit 1
        touch ready
        for i in $(seq 1 200); do
            if ! kill -0 "$SUPERVISOR" 2>/dev/null; then
                CLAUDE_WORKER_TEST_PHASE=detached "$BIN" -test.run '^TestClaudeWorkerPhase$' && echo worker-finished
                exit
            fi
            sleep .02
        done
    `
	cmd := exec.Command("/bin/sh", "-c", `
        export SUPERVISOR=$$
        sleep .04
        /bin/sh -c "$SCRIPT" &
        for i in $(seq 1 200); do
            if test -f ready; then exit 0; fi
            sleep .02
        done
        exit 1
    `)
	cmd.Dir = root
	cmd.Env = []string{"PATH=/usr/bin:/bin", "GORACE=atexit_sleep_ms=0", "BIN=" + exe, "SCRIPT=" + worker,
		"TEST_REPO=" + cfg.ControlRepo, "TEST_DIR=" + cfg.LoopDir, "TEST_TOKEN=" + lease.Token, "TEST_RUNNER=" + strconv.Itoa(os.Getpid())}
	// CombinedOutput waits for the surviving worker to close its pipe.
	cmd.WaitDelay = 8 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "worker-finished") {
		t.Fatalf("fixture: %v\n%s", err, out)
	}
	cleanup()
	if _, err := os.Stat(claudeRecordPath(cfg, "bob")); !os.IsNotExist(err) {
		t.Fatalf("record survived cleanup: %v", err)
	}
}

func TestClaudeWorkerPhase(t *testing.T) {
	phase := os.Getenv("CLAUDE_WORKER_TEST_PHASE")
	if phase == "" {
		return
	}
	root := os.Getenv("TEST_REPO")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", root)
	t.Setenv("AGENTCHUTE_LOOP_DIR", os.Getenv("TEST_DIR"))
	t.Setenv("AGENTCHUTE_AGENT_ID", "bob")
	t.Setenv("AGENTCHUTE_RUNNER_PID", os.Getenv("TEST_RUNNER"))
	t.Setenv("AGENTCHUTE_SERVE_TOKEN", os.Getenv("TEST_TOKEN"))
	t.Setenv("AGENTCHUTE_GUARD", "1")
	t.Setenv("CLAUDE_PID", os.Getenv("TEST_WORKER"))
	t.Setenv("CLAUDE_CODE_SESSION_ID", "session")
	cfg, err := loop.Discover(loop.DiscoverOpts{Cwd: root, EnvLoopDir: os.Getenv("TEST_DIR")})
	if err != nil {
		t.Fatal(err)
	}
	hookStdin = func() *os.File { return os.Stdin }
	stop := func(session string) (int, error) {
		t.Helper()
		out, err := captureStdout(t, func() error {
			body := fmt.Sprintf(`{"session_id":%q,"hook_event_name":"Stop"}`, session)
			return withStdin(t, body, func() error { return cmdTurnEnd([]string{"--json"}) })
		})
		var status turnEndJSON
		if err == nil {
			if e := json.Unmarshal([]byte(out), &status); e != nil {
				t.Fatal(e)
			}
		}
		return len(status.Archived), err
	}
	refuse := func(t *testing.T) {
		t.Helper()
		if err := cmdCheck(nil); !errors.Is(err, errForeignRunnerEnv) {
			t.Fatalf("expected foreign runner refusal, got %v", err)
		}
	}
	if phase == "relay" {
		// The test binary between us and the worker is not a shell.
		refuse(t)
		return
	}
	t.Run("same birth tick", func(t *testing.T) {
		original := processBirth
		t.Cleanup(func() { processBirth = original })
		processBirth = func(pid int) uint64 {
			if pid == os.Getpid() {
				return original(os.Getppid())
			}
			return original(pid)
		}
		if phase == "bind" {
			if err := cmdCheck(nil); err != nil {
				t.Fatal(err)
			}
			if _, err := stop("session"); err != nil {
				t.Fatal(err)
			}
			if r, ok := readClaudeRecord(cfg, "bob"); !ok || r.Worker != 0 {
				t.Fatal("bound in the worker's birth tick")
			}
			if err := loop.InvalidateReceiveCompletion(cfg, "bob"); err != nil {
				t.Fatal(err)
			}
		} else {
			refuse(t)
		}
	})
	if phase == "bind" {
		// Without receive completion there is nothing to bind, even on exit 0.
		if _, err := stop("session"); err != nil {
			t.Fatal(err)
		}
		if r, ok := readClaudeRecord(cfg, "bob"); !ok || r.Worker != 0 {
			t.Fatal("bound without completed receive")
		}
		if err := cmdCheck(nil); err != nil {
			t.Fatal(err)
		}
		if _, err := stop("wrong"); err != nil {
			t.Fatal(err)
		}
		if r, ok := readClaudeRecord(cfg, "bob"); !ok || r.Worker != 0 {
			t.Fatal("unexpected enrollment")
		}
		// Two callers can see the same empty slot before either Stop returns.
		pending, err := requireRunnerAncestry("turn-end", "", "", "", []byte(`{"session_id":"session","hook_event_name":"Stop"}`))
		if err != nil || pending == nil {
			t.Fatalf("missing pending Stop: %v", err)
		}
		if _, err := stop("session"); err != nil {
			t.Fatal(err)
		}
		pending.record.Session = claudeDigest("other")
		pending.bind()
		if r, ok := readClaudeRecord(cfg, "bob"); !ok || r.Worker != os.Getppid() || r.Session != claudeDigest("session") {
			t.Fatalf("worker not bound: %d", r.Worker)
		}
		return
	}
	if !errors.Is(runnerAncestryCheck(), errForeignRunnerEnv) {
		t.Fatal("expected parent loss")
	}
	t.Run("cycle above worker", func(t *testing.T) {
		original := parentPIDOf
		t.Cleanup(func() { parentPIDOf = original })
		parentPIDOf = func(pid int) (int, error) {
			if pid == os.Getppid() {
				return os.Getpid(), nil
			}
			return original(pid)
		}
		refuse(t)
	})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	relay := exec.Command(exe, "-test.run", "^TestClaudeWorkerPhase$")
	relay.Env = append(os.Environ(), "CLAUDE_WORKER_TEST_PHASE=relay")
	if out, err := relay.CombinedOutput(); err != nil {
		t.Fatalf("non-shell relay: %v %s", err, out)
	}
	if err := cmdSend([]string{"--to", "alice", "--body", "response"}); err != nil {
		t.Fatal(err)
	}
	sent, body := completionSend(t, cfg, "task")
	if err := cmdCheck(nil); err != nil {
		t.Fatal(err)
	}
	if err := cmdAck(nil); err == nil || !strings.Contains(err.Error(), "guarded") {
		t.Fatalf("manual ack: %v", err)
	}
	input := `{"session_id":"session","hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"agentchute ack"}}`
	out, err := captureStdout(t, func() error { return runGuardHook([]string{"--pre-tool-use"}, strings.NewReader(input)) })
	if err != nil || !strings.Contains(out, `"deny"`) {
		t.Fatalf("guard: %v %s", err, out)
	}
	if _, err := stop("wrong"); !errors.Is(err, errForeignRunnerEnv) {
		t.Fatalf("switched session: %v", err)
	}
	if _, err := loop.ReadGuardLatch(cfg, "bob"); err != nil {
		t.Fatalf("foreign Stop cleared latch: %v", err)
	}
	// A valid launcher cannot commit a different completed set.
	if err := loop.SaveReceiveCompletion(cfg, "bob", resolveGuardSession(), loop.ReceiveSetOf([]string{"other"})); err != nil {
		t.Fatal(err)
	}
	if n, err := stop("session"); n != 0 || err != nil && !errors.Is(err, errBlocked) {
		t.Fatalf("mismatch: %d %v", n, err)
	}
	if completionLocation(t, cfg, sent, body) != "claimed" {
		t.Fatal("archived wrong set")
	}
	if err := cmdCheck(nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{1, 0} {
		if n, err := stop("session"); n != want || err != nil {
			t.Fatalf("archived %d, want %d: %v", n, want, err)
		}
	}
	if completionLocation(t, cfg, sent, body) != "archive" {
		t.Fatal("missing archive")
	}
	for _, args := range [][]string{{"--as", "alice"}, {"--control-repo", root + "-other"}, {"--loop-dir", filepath.Join(root, "other")}} {
		if err := cmdCheck(args); !errors.Is(err, errForeignRunnerEnv) {
			t.Fatalf("accepted override %v: %v", args, err)
		}
	}
	for name, value := range map[string]string{
		"CLAUDE_PID": "", "CLAUDE_CODE_SESSION_ID": "changed", "AGENTCHUTE_GUARD": "", "AGENTCHUTE_CONTROL_REPO": "ssh://fixture.invalid/other",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if err := cmdCheck(nil); !errors.Is(err, errForeignRunnerEnv) {
				t.Fatalf("accepted %s: %v", name, err)
			}
		})
	}
	record, _ := readClaudeRecord(cfg, "bob")
	changed := record
	changed.WorkerBirth++
	if err := changed.save(cfg); err != nil {
		t.Fatal(err)
	}
	if err := cmdCheck(nil); !errors.Is(err, errForeignRunnerEnv) {
		t.Fatalf("accepted reused PID: %v", err)
	}
	if err := record.save(cfg); err != nil {
		t.Fatal(err)
	}
	claim, err := loop.ReadServeClaim(cfg, "bob")
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*loop.ServeClaim){
		"expired": func(c *loop.ServeClaim) { c.LastSeen = time.Now().Add(-time.Minute) },
		"future":  func(c *loop.ServeClaim) { c.LastSeen = time.Now().Add(time.Minute) },
		"rotated": func(c *loop.ServeClaim) { c.ServeToken = "replacement" },
		"boot":    func(c *loop.ServeClaim) { c.BootRef = "other" },
		"runner":  func(c *loop.ServeClaim) { c.PID++ },
	} {
		t.Run(name, func(t *testing.T) {
			changed := *claim
			mutate(&changed)
			writeCatalogClaim(t, cfg, changed)
			refuse(t)
		})
	}
	writeCatalogClaim(t, cfg, *claim)
}
