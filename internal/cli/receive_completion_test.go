//go:build unix

package cli

import (
	"bufio"
	"bytes"
	"context"

	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/agentchute/agentchute/internal/hubclient"
	"github.com/agentchute/agentchute/internal/hubwire"
	"github.com/agentchute/agentchute/internal/loop"
	"github.com/agentchute/agentchute/internal/op"
)

type completionWriteFunc func([]byte) (int, error)

func TestReceiveRequiresRemoteTerminalAfterCompleteMessage(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	sent, body := completionSend(t, cfg, "last message body")
	lease := completionLease(t, cfg)
	remote, err := loop.ParseRemoteURL("ssh://fixture.invalid/receive-terminal")
	if err != nil {
		t.Fatal(err)
	}
	if err := hubclient.WriteHubConfig(remote.HubID, &hubclient.HubConfig{URL: remote.URL, JoinedAs: []string{"bob"}, Pool: root, Pool12: fixturePoolID}); err != nil {
		t.Fatal(err)
	}
	saved := openRemoteOneShot
	t.Cleanup(func() { openRemoteOneShot = saved })
	done := make(chan error, 1)
	openRemoteOneShot = func(_ *loop.Config, actor string) (*hubclient.OneShot, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			r, w := hubwire.NewReader(server), hubwire.NewWriter(server)
			hello, err := r.Read()
			if err == nil {
				err = w.Write(hubwire.HelloOK{ResponseBase: hubwire.ResponseBase{T: "hello-ok", Re: hello.ID}, V: 2, Agent: actor}, nil)
			}
			if err == nil {
				var req hubwire.RawFrame
				req, err = r.Read()
				if err == nil {
					err = w.Write(hubwire.Message{ResponseBase: hubwire.ResponseBase{T: "msg", Re: req.ID}, Filename: sent.Filename, Sender: "alice", Stamp: time.Now().UTC().Format(time.RFC3339Nano)}, body)
				}
			}
			done <- err // Disconnect before check-ok.
		}()
		return hubclient.OpenOneShotTransport(client, remote, actor, "test")
	}
	var out bytes.Buffer
	err = checkTo([]string{"--as", "bob", "--control-repo", remote.URL}, &out)
	if serverErr := <-done; serverErr != nil {
		t.Fatal(serverErr)
	}
	if err == nil || !strings.Contains(out.String(), "last message body") {
		t.Fatalf("check: %v, output %q", err, out.String())
	}
	if _, err := loop.ReadReceiveCompletion(&loop.Config{LoopDir: remote.ShadowLoopDir}, "bob", lease.Token); err == nil {
		t.Fatal("missing terminal recorded receive/output completion")
	}
}

func TestHeldTaskCanReceiveItsReplyBeforeStop(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	completionSend(t, cfg, strings.Repeat("initial work ", 1300))
	lease := completionLease(t, cfg)
	args := []string{"--as", "bob", "--control-repo", root}
	if err := checkTo(args, io.Discard); err != nil {
		t.Fatal(err)
	}
	ask, err := op.Send(cfg, op.Context{ActorID: "bob"}, op.SendReq{To: "alice", Ask: true, Content: loop.ComposeMessage("bob", "", "need answer"), ServeToken: lease.Token})
	if err != nil {
		t.Fatal(err)
	}
	_, err = op.Send(cfg, op.Context{ActorID: "alice"}, op.SendReq{To: "bob", Content: loop.ComposeMessage("alice", ask.Ref, "answer to the open task")})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := checkTo(args, &out); err != nil || !strings.Contains(out.String(), "initial work") || !strings.Contains(out.String(), "answer to the open task") {
		t.Fatalf("same-turn reply: %v", err)
	}
	if ledger, err := loop.LoadOwedLedger(cfg, "bob"); err != nil || len(ledger.OutstandingOwed()) != 0 {
		t.Fatalf("reply obligation: %v %v", ledger, err)
	}
	if stop := completionStop(t, root, false); len(stop.Archived) != 2 {
		t.Fatal(stop)
	}
}

func TestUnreadableHeldReportedAcrossTurns(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	msg, _ := completionSend(t, cfg, "held body")
	completionLease(t, cfg)
	args := []string{"--as", "bob", "--control-repo", root}
	if err := checkTo(args, io.Discard); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cfg.AgentClaimedDir("bob"), msg.Filename)
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0600) })
	for i := 0; i < 2; i++ {
		if err := checkTo(args, io.Discard); err == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("check: %v", err)
		}
		if stop := completionStop(t, root, false); len(stop.Archived) != 0 || stop.ClaimedResidue != 1 {
			t.Fatal(stop)
		}
		if _, err := loop.ReadGuardLatch(cfg, "bob"); !os.IsNotExist(err) {
			t.Fatalf("latch: %v", err)
		}
	}
	if err := loop.SaveRunnerState(cfg, loop.RunnerState{AgentID: "bob", Status: "active", PendingWake: true}); err != nil {
		t.Fatal(err)
	}
	status, err := captureStdout(t, func() error { return cmdStatus(args) })
	if err != nil {
		t.Fatal(err)
	}
	doctor := checkInboxState(cfg, "bob")
	for _, output := range []string{status, doctor.Message} {
		for _, want := range []string{msg.Filename, "oldest waiting", "cue parked", "without confirmed receive/output completion"} {
			if !strings.Contains(output, want) {
				t.Fatalf("missing %q in %s", want, output)
			}
		}
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkTo(args, io.Discard); err != nil {
		t.Fatal(err)
	}
	if stop := completionStop(t, root, false); len(stop.Archived) != 1 {
		t.Fatal(stop)
	}
}

// The child writes its real stdout through a PTY or a pipe, as a wrapper does.
func TestInterruptedOutputChild(t *testing.T) {
	if os.Getenv("ACTEST_RECEIVE_OUTPUT_CHILD") != "1" {
		return
	}
	t.Setenv("AGENTCHUTE_SERVE_TOKEN", os.Getenv("ACTEST_RECEIVE_TOKEN"))
	t.Setenv("AGENTCHUTE_GUARD", "1")
	if err := cmdCheck([]string{"--as", "bob", "--budget-bytes", "0", "--control-repo", os.Getenv("ACTEST_RECEIVE_ROOT")}); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestInterruptedSecondMessage(t *testing.T) {
	for _, mode := range []string{"PTY hangup", "pipe closed", "child killed"} {
		t.Run(mode, func(t *testing.T) {
			root, cfg := setupConsumeFixture(t)
			a, bodyA := completionSend(t, cfg, "first body")
			b, bodyB := completionSend(t, cfg, "second-start\n"+strings.Repeat(strings.Repeat("x", 200)+"\n", 1000)+"second-end")
			lease := completionLease(t, cfg)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestInterruptedOutputChild$")
			child.Dir = root
			child.Env = append(os.Environ(), "ACTEST_RECEIVE_OUTPUT_CHILD=1", "ACTEST_RECEIVE_TOKEN="+lease.Token, "ACTEST_RECEIVE_ROOT="+root)
			var out io.ReadCloser
			var err error
			if mode == "PTY hangup" {
				out, err = pty.Start(child)
			} else {
				out, err = child.StdoutPipe()
				if err == nil {
					err = child.Start()
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			reader := bufio.NewReader(out)
			for {
				line, err := reader.ReadString('\n')
				if err != nil {
					t.Fatalf("before second message: %v", err)
				}
				if strings.Contains(line, "second-start") {
					break
				}
			}
			if mode == "child killed" {
				if err := child.Process.Kill(); err != nil {
					t.Fatal(err)
				}
			}
			out.Close()
			if err := child.Wait(); err == nil || ctx.Err() != nil {
				t.Fatalf("child: %v, context: %v", err, ctx.Err())
			}
			if stop := completionStop(t, root, false); len(stop.Archived) != 0 || stop.ClaimedResidue != 2 {
				t.Fatal(stop)
			}
			args := []string{"--as", "bob", "--control-repo", root}
			var recovered bytes.Buffer
			if err := checkTo(args, &recovered); err != nil || !strings.Contains(recovered.String(), "second-end") {
				t.Fatalf("recovery: %v", err)
			}
			if stop := completionStop(t, root, false); len(stop.Archived) != 2 || completionLocation(t, cfg, a, bodyA) != "archive" || completionLocation(t, cfg, b, bodyB) != "archive" {
				t.Fatal(stop)
			}
		})
	}
}

func TestOverlappingReceiveRecordsOnlyItsOwnOutput(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	completionSend(t, cfg, "message A")
	completionLease(t, cfg)
	args := []string{"--as", "bob", "--control-repo", root}
	var startedSecond bool
	err := checkTo(args, completionWriteFunc(func(p []byte) (int, error) {
		if !startedSecond && bytes.Contains(p, []byte("message A")) {
			startedSecond = true
			completionSend(t, cfg, "message B")
			err := checkTo(args, completionWriteFunc(func(part []byte) (int, error) {
				if bytes.Contains(part, []byte("message B")) {
					return len(part) - 1, nil
				}
				return len(part), nil
			}))
			if !errors.Is(err, io.ErrShortWrite) {
				t.Fatalf("second receive: %v", err)
			}
		}
		return len(p), nil
	}))
	if err != nil || !startedSecond {
		t.Fatalf("first receive: %v, second started=%v", err, startedSecond)
	}
	if out := completionStop(t, root, false); len(out.Archived) != 0 || out.ClaimedResidue != 2 {
		t.Fatalf("incomplete overlapping batch: %+v", out)
	}
	if err := checkTo(args, io.Discard); err != nil {
		t.Fatal(err)
	}
	if out := completionStop(t, root, false); len(out.Archived) != 2 {
		t.Fatalf("ordinary recovery: %+v", out)
	}
}

func TestGoodCheckThenFailedReplayInvalidatesCompletion(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	completionSend(t, cfg, "original body")
	completionLease(t, cfg)
	args := []string{"--as", "bob", "--control-repo", root}
	if err := checkTo(args, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := checkTo(args, completionWriteFunc(func([]byte) (int, error) { return 0, io.ErrClosedPipe })); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if err := checkTo(append(args, "--no-archive"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if out := completionStop(t, root, false); len(out.Archived) != 0 || out.ClaimedResidue != 1 {
		t.Fatalf("failed replay, then peek: %+v", out)
	}
	if err := cmdAck(args); !errors.Is(err, errReceiveIncomplete) {
		t.Fatalf("guarded ack after latch cleared: %v", err)
	}
	if err := checkTo(args, io.Discard); err != nil {
		t.Fatal(err)
	}
	if out := completionStop(t, root, false); len(out.Archived) != 1 {
		t.Fatal(out)
	}
}

func (f completionWriteFunc) Write(p []byte) (int, error) { return f(p) }

func completionSend(t *testing.T, cfg *loop.Config, body string) (op.SendResp, []byte) {
	t.Helper()
	content := loop.ComposeMessage("alice", "", body)
	sent, err := op.Send(cfg, op.Context{ActorID: "alice"}, op.SendReq{To: "bob", Content: content})
	if err != nil || !sent.Committed {
		t.Fatalf("send: %+v %v", sent, err)
	}
	return sent, content
}

func completionLease(t *testing.T, cfg *loop.Config) *loop.ServeLease {
	t.Helper()
	lease, err := loop.AcquireServeLease(cfg, "bob")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_GUARD", "1")
	t.Setenv("AGENTCHUTE_SERVE_TOKEN", lease.Token)
	return lease
}

// Return the sole on-disk location of this specific canonical identity and
// compare its complete bytes. Counts alone could hide a different message.
func completionLocation(t *testing.T, cfg *loop.Config, sent op.SendResp, body []byte) string {
	t.Helper()
	id, ok := loop.ParseTsFilename(sent.Filename)
	id.To = "bob"
	if !ok || id.RefString() != sent.Ref {
		t.Fatal("invalid send identity")
	}
	places := map[string]string{"raw": filepath.Join(cfg.AgentInboxDir("bob"), sent.Filename),
		"claimed": filepath.Join(cfg.AgentClaimedDir("bob"), sent.Filename)}
	paths, err := filepath.Glob(filepath.Join(cfg.ArchiveDir(), "*_to-bob_"+sent.Filename))
	if err != nil || len(paths) > 1 {
		t.Fatalf("archives: %v %v", paths, err)
	}
	if len(paths) == 1 {
		places["archive"] = paths[0]
	}
	found := ""
	for label, path := range places {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !bytes.Equal(data, body) || found != "" {
			t.Fatalf("identity %s at %s: %v (also at %q or bytes changed)", sent.Ref, label, err, found)
		}
		found = label
	}
	if found == "" {
		t.Fatalf("lost identity %s", sent.Ref)
	}
	return found
}

func completionStop(t *testing.T, root string, blocked bool) turnEndJSON {
	t.Helper()
	out, err := captureStdout(t, func() error {
		return cmdTurnEnd([]string{"--as", "bob", "--vendor", "test", "--control-repo", root, "--json"})
	})
	if err != nil && !errors.Is(err, errBlocked) {
		t.Fatalf("stop: %v %s", err, out)
	}
	var status turnEndJSON
	if err := json.Unmarshal([]byte(out), &status); err != nil || status.Blocked != blocked {
		t.Fatalf("stop: %v %s", err, out)
	}
	return status
}

func TestReceiveOutputFailure(t *testing.T) {
	for _, row := range []string{"first-body-write", "foreign-replay", "remote-read-ahead"} {
		t.Run(row, func(t *testing.T) {
			root, cfg := setupConsumeFixture(t)
			latchCfg := cfg
			a, aBody := completionSend(t, cfg, "BODY-BEGIN\nBODY-END")
			b, bBody := completionSend(t, cfg, "later message")
			lease := completionLease(t, cfg)
			if row == "remote-read-ahead" {
				writeFixturePoolID(t, root)
				remote, err := loop.ParseRemoteURL("ssh://fixture.invalid/receive-review")
				if err != nil {
					t.Fatal(err)
				}
				hubRoot := root
				if err := hubclient.WriteHubConfig(remote.HubID, &hubclient.HubConfig{URL: remote.URL, JoinedAs: []string{"bob"}, Pool: hubRoot, Pool12: fixturePoolID}); err != nil {
					t.Fatal(err)
				}
				saved := openRemoteOneShot
				t.Cleanup(func() { openRemoteOneShot = saved })
				openRemoteOneShot = func(_ *loop.Config, actor string) (*hubclient.OneShot, error) {
					s := startHubSession(t, hubRoot, actor, hubSessionTiming{}, nil, nil)
					return hubclient.OpenOneShotTransport(s.conn, remote, actor, "test-client")
				}
				root = remote.URL
				latchCfg = &loop.Config{LoopDir: remote.ShadowLoopDir}
			}
			args := []string{"--as", "bob", "--control-repo", root}
			if row == "foreign-replay" {
				if err := checkTo(append(args, "--limit", "1"), io.Discard); err != nil {
					t.Fatal(err)
				}
				prior, err := loop.ReadGuardLatch(cfg, "bob")
				if err != nil || prior.Session != lease.Token {
					t.Fatalf("old latch: %+v, %v", prior, err)
				}
				if err := loop.ReleaseLease(lease); err != nil {
					t.Fatal(err)
				}
				lease = completionLease(t, cfg)
				if lease.Token == prior.Session {
					t.Fatal("lease did not rotate")
				}
				if r := completionStop(t, root, true); len(r.Archived) != 0 {
					t.Fatal("foreign stop archived A")
				}
			}
			var seen bytes.Buffer
			failed := false
			err := checkTo(args, completionWriteFunc(func(p []byte) (int, error) {
				if failed {
					t.Fatal("renderer attempted another write after failure")
				}
				n := bytes.Index(p, []byte("BODY-BEGIN"))
				if n < 0 {
					return seen.Write(p)
				}
				if row == "remote-read-ahead" {
					// Hold the client renderer at A until the independent hub
					// producer removes B's inbox name after linking its claimed copy.
					deadline := time.Now().Add(2 * time.Second)
					for {
						_, err := os.Stat(filepath.Join(cfg.AgentInboxDir("bob"), b.Filename))
						if os.IsNotExist(err) {
							break
						}
						if err != nil || time.Now().After(deadline) {
							t.Fatalf("waiting for hub claim of B: %v", err)
						}
						time.Sleep(time.Millisecond)
					}
				}
				l, err := loop.ReadGuardLatch(latchCfg, "bob")
				if err != nil || l.Session != lease.Token {
					t.Fatalf("latch at failure: %+v, %v", l, err)
				}
				failed = true
				if row != "first-body-write" {
					n += len("BODY-")
				} else {
					n = 0
				}
				seen.Write(p[:n])
				return n, io.ErrClosedPipe
			}))
			if !failed || !errors.Is(err, io.ErrClosedPipe) || strings.Contains(seen.String(), "BODY-END") {
				t.Fatalf("failed=%v err=%v output=%q", failed, err, seen.String())
			}
			replayed := strings.Contains(seen.String(), "[REDELIVERED")
			if replayed != (row == "foreign-replay") {
				t.Fatalf("unexpected replay=%t", replayed)
			}
			beforeA := completionLocation(t, cfg, a, aBody)
			beforeB := completionLocation(t, cfg, b, bBody)
			remote := row == "remote-read-ahead"
			if beforeA != "claimed" || (remote && beforeB != "claimed") || (!remote && beforeB != "raw") {
				t.Fatalf("at failure A=%s B=%s", beforeA, beforeB)
			}
			if err := cmdAck(args); err == nil || !strings.Contains(err.Error(), "claimed mail is guarded this session") {
				t.Fatalf("guarded ack before Stop: %v", err)
			}
			r := completionStop(t, root, !remote)
			afterA, afterB := completionLocation(t, cfg, a, aBody), completionLocation(t, cfg, b, bBody)
			if afterA != beforeA || afterB != beforeB || len(r.Archived) != 0 {
				t.Fatalf("after Stop A=%s B=%s", afterA, afterB)
			}
			var recovery bytes.Buffer
			if err := checkTo(args, &recovery); err != nil || !strings.Contains(recovery.String(), a.Filename) || !strings.Contains(recovery.String(), "BODY-END") || !strings.Contains(recovery.String(), b.Filename) {
				t.Fatalf("recheck %v: %s", err, recovery.String())
			}
			if recovered := completionStop(t, root, false); len(recovered.Archived) != 2 || completionLocation(t, cfg, a, aBody) != "archive" || completionLocation(t, cfg, b, bBody) != "archive" {
				t.Fatalf("recovery archived %v", recovered.Archived)
			}
		})
	}
}

func TestReceiveDeathBeforeEmit(t *testing.T) {
	// Build the CLI with one process-exit fault in an ephemeral
	// source overlay. There is no failpoint in the production binary/patch.
	src := filepath.Join(repoRootForTests(), "internal", "op", "claim.go")
	original := string(mustRead(t, src))
	key := "\t\tsum.Claimed++\n\t\tif err := emitMessage(emit, agentID, msg, content, false);"
	if strings.Count(original, key) != 1 {
		t.Fatal("locate the successful claim immediately before its emission")
	}
	tmp := t.TempDir()
	hooked := filepath.Join(tmp, "claim.go")
	mustWrite(t, hooked, []byte(strings.Replace(original, key, "\t\tos.Exit(87) // test-only process death after fenced claim\n"+key, 1)))
	mapping, err := json.Marshal(map[string]any{"Replace": map[string]string{src: hooked}})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(tmp, "overlay.json")
	mustWrite(t, overlay, mapping)
	bin := filepath.Join(tmp, "agentchute")
	build := exec.Command("go", "build", "-overlay", overlay, "-o", bin, ".")
	build.Dir = repoRootForTests()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}

	root, cfg := setupConsumeFixture(t)
	a, body := completionSend(t, cfg, "BODY-BEGIN\nBODY-END")
	completionLease(t, cfg)
	child := exec.Command(bin, "check", "--as", "bob")
	child.Dir = root
	out, err := child.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 87 || len(out) != 0 {
		t.Fatalf("death: %v, %q", err, out)
	}
	if _, err := loop.ReadGuardLatch(cfg, "bob"); !os.IsNotExist(err) {
		t.Fatalf("latch at death: %v", err)
	}
	before := completionLocation(t, cfg, a, body)
	r := completionStop(t, root, false)
	after := completionLocation(t, cfg, a, body)
	if before != "claimed" || after != "claimed" || len(r.Archived) != 0 {
		t.Fatalf("before=%s after=%s stop=%+v", before, after, r)
	}
	var retry bytes.Buffer
	if err := checkTo([]string{"--as", "bob", "--control-repo", root}, &retry); err != nil || !strings.Contains(retry.String(), "BODY-END") {
		t.Fatalf("recheck: %v, %q", err, retry.String())
	}
	if r := completionStop(t, root, false); len(r.Archived) != 1 || completionLocation(t, cfg, a, body) != "archive" {
		t.Fatalf("after recovery: %+v", r)
	}
}

func TestUnlistableHeldFolderStatusAndDoctor(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	path := cfg.AgentClaimedDir("bob")
	// ENOTDIR works even as root; EACCES is also checked when enforced.
	for _, tc := range []struct {
		name   string
		dir    bool
		detail string
	}{{"not-a-directory", false, "not a directory"}, {"unreadable", true, "permission denied"}} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.dir {
				if err := os.MkdirAll(path, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(path, 0); err != nil {
					t.Fatal(err)
				}
				defer os.Chmod(path, 0700)
				if _, err := os.ReadDir(path); err == nil {
					t.Skip("process can bypass directory permissions")
				}
			} else {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("obstruction"), 0600); err != nil {
					t.Fatal(err)
				}
				defer os.Remove(path)
			}
			bad := filepath.Join(cfg.AgentInboxDir("bob"), "unparseable.md")
			if err := os.WriteFile(bad, []byte("malformed"), 0600); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(bad)
			status, err := captureStdout(t, func() error { return cmdStatus([]string{"--control-repo", root, "--as", "bob"}) })
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range []string{status, checkInboxState(cfg, "bob").Message} {
				if !strings.Contains(s, "held-mail obstruction") || !strings.Contains(s, filepath.Base(path)) || !strings.Contains(s, tc.detail) {
					t.Fatal(s)
				}
			}
		})
	}
}
