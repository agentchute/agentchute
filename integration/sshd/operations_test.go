//go:build sshd_integration

package sshd

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
	"github.com/agentchute/agentchute/internal/op"
)

// Hold the hub's own agent lock while the client is killed. The hub can replay
// A without the lock, but cannot claim B until after the client has exited.
func TestSSHDHubClaimsAfterReceiverDies(t *testing.T) {
	h := newSSHDHarness(t)
	checkout := h.newCheckout()
	const id = "receive-test"
	for _, args := range [][]string{{"hub", "join", h.remote.URL, "--as", id}, {"register", "--as", id, "--vendor", "test"}} {
		if out, stderr, err := h.runCLI(checkout, args...); err != nil {
			t.Fatalf("fixture %v: %v %s %s", args, err, out, stderr)
		}
	}
	lease, err := loop.AcquireServeLease(h.cfg, id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = loop.ReleaseLease(lease) })
	deliver := func(body string) string {
		t.Helper()
		sent, err := op.Send(h.cfg, op.Context{ActorID: "grok"}, op.SendReq{To: id, Content: loop.ComposeMessage("grok", "", body)})
		if err != nil {
			t.Fatal(err)
		}
		return sent.Filename
	}
	deliver("receive-A-marker")
	_, err = op.Claim(h.cfg, op.Context{ActorID: id}, op.ClaimReq{ServeToken: lease.Token}, func(op.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	b := deliver("receive-B-marker")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := func(args ...string) *exec.Cmd {
		c := exec.CommandContext(ctx, h.binary, args...)
		c.Dir = checkout
		c.Env = h.commandEnv("AGENTCHUTE_SERVE_TOKEN="+lease.Token, "AGENTCHUTE_GUARD=1")
		return c
	}
	err = loop.WithAgentLock(h.cfg, id, func() error {
		child := cmd("check", "--as", id)
		out, err := child.StdoutPipe()
		if err != nil {
			return err
		}
		if err := child.Start(); err != nil {
			return err
		}
		reader := bufio.NewReader(out)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				_ = child.Process.Kill()
				_ = child.Wait()
				return err
			}
			if strings.Contains(line, "receive-A-marker") {
				break
			}
		}
		if err := child.Process.Kill(); err != nil {
			return err
		}
		if err := child.Wait(); err == nil {
			return fmt.Errorf("receiver exited normally before interruption")
		}
		_, err = os.Stat(filepath.Join(h.cfg.AgentInboxDir(id), b))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for {
		_, err := os.Stat(filepath.Join(h.cfg.AgentClaimedDir(id), b))
		if err == nil {
			break
		}
		if !os.IsNotExist(err) || ctx.Err() != nil {
			t.Fatalf("hub did not claim B after receiver exit: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	stop := func(wantHeld, wantFiled int) {
		t.Helper()
		out, err := cmd("turn-end", "--as", id, "--vendor", "test", "--json").Output()
		var result struct {
			ClaimedResidue int               `json:"claimed_residue"`
			Archived       []json.RawMessage `json:"archived"`
		}
		if err != nil || json.Unmarshal(out, &result) != nil || result.ClaimedResidue != wantHeld || len(result.Archived) != wantFiled {
			t.Fatalf("turn-end: %v %s", err, out)
		}
	}
	stop(2, 0)
	out, err := cmd("check", "--as", id).Output()
	if err != nil || !strings.Contains(string(out), "receive-A-marker") || !strings.Contains(string(out), "receive-B-marker") {
		t.Fatalf("recovery: %v %s", err, out)
	}
	stop(0, 2)
}

func TestSSHDRegisterFieldAndSweepSemantics(t *testing.T) {
	h := newSSHDHarness(t)
	client, cancel := openOneShot(t, h, "codex")
	defer cancel()
	vendor := "bespoke"
	bio := "preserve me\n"
	resp, err := client.Register(op.RegisterReq{Vendor: &vendor, Host: "old-machine", Bio: &bio})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Reg.Vendor != vendor || resp.Reg.Host != "old-machine" || resp.Reg.Body != bio {
		t.Fatalf("initial register = %+v", resp.Reg)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}

	client, cancel = openOneShot(t, h, "codex")
	defer cancel()
	resp, err = client.Register(op.RegisterReq{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Reg.Vendor != vendor || resp.Reg.Body != bio {
		t.Fatalf("nil fields did not preserve existing values: %+v", resp.Reg)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}

	client, cancel = openOneShot(t, h, "codex")
	defer cancel()
	empty := ""
	resp, err = client.Register(op.RegisterReq{Bio: &empty})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Reg.Body != "" {
		t.Fatalf("empty bio did not clear body: %q", resp.Reg.Body)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}

	staleVendor := "stale"
	if _, err := op.Register(h.cfg, op.Context{ActorID: "stale-peer"}, op.RegisterReq{Vendor: &staleVendor, Host: "gone"}, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	client, cancel = openOneShot(t, h, "codex")
	defer cancel()
	if _, err := client.Register(op.RegisterReq{Sweep: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(h.cfg.AgentRegistrationPath("stale-peer")); err != nil {
		t.Fatalf("sweep=false removed peer: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}

	client, cancel = openOneShot(t, h, "codex")
	defer cancel()
	resp, err = client.Register(op.RegisterReq{Sweep: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(h.cfg.AgentRegistrationPath("stale-peer")); !os.IsNotExist(err) {
		t.Fatalf("sweep=true left stale peer: %v", err)
	}
	if len(resp.Warnings) != 0 {
		t.Fatalf("sweep warnings = %v", resp.Warnings)
	}
	if _, err := os.Stat(filepath.Join(h.remote.ShadowLoopDir, "agents", "stale-peer.md")); !os.IsNotExist(err) {
		t.Fatalf("remote sweep touched shadow: %v", err)
	}
}

func TestSSHDRemoteStatusRowsAnd64KiBPrefix(t *testing.T) {
	h := newSSHDHarness(t)
	checkout := h.newCheckout()
	stdout, stderr, err := h.runCLI(checkout, "hub", "join", h.remote.URL, "--as", "status-reader")
	if err != nil {
		t.Fatalf("hub join: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
	stdout, stderr, err = h.runCLI(checkout, "register", "--as", "status-reader", "--vendor", "test")
	if err != nil {
		t.Fatalf("remote register: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
	vendor := "test"
	for _, id := range []string{"alpha", "bravo", "zulu"} {
		host := id + "-host"
		if id == "zulu" {
			host = strings.Repeat("z", 66<<10)
		}
		if _, err := op.Register(h.cfg, op.Context{ActorID: id}, op.RegisterReq{Vendor: &vendor, Host: host}, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}
	client, cancel := openOneShot(t, h, "codex")
	defer cancel()
	status, err := client.Status(func(op.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, agent := range status.Agents {
		found[agent.AgentID] = true
	}
	if !found["alpha"] || !found["bravo"] || found["zulu"] {
		t.Fatalf("status prefix ids = %v", found)
	}
	if !status.Truncated {
		t.Fatal("status response did not report truncation")
	}
	stdout, stderr, err = h.runCLI(checkout, "status", "--as", "status-reader")
	want := "note: listing truncated by the hub at the first row that would exceed 64 rows or a 64 KiB response; later agent ids are missing."
	if err != nil || !strings.Contains(stdout, "alpha") || !strings.Contains(stdout, "bravo") || strings.Contains(stdout, "zulu") || !strings.Contains(stdout, want) {
		t.Fatalf("truncated status = %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
}

func TestSSHDRemoteHeldObstruction(t *testing.T) {
	h := newSSHDHarness(t)
	checkout := h.newCheckout()
	const id = "zz-held-reader"
	run := func(args ...string) string {
		t.Helper()
		out, stderr, err := h.runCLI(checkout, args...)
		if err != nil {
			t.Fatalf("%v: %v\n%s\n%s", args, err, out, stderr)
		}
		return out
	}
	run("hub", "join", h.remote.URL, "--as", id)
	run("register", "--as", id, "--vendor", "test")
	path := h.cfg.AgentClaimedDir(id)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("obstruction"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"status", "doctor"} {
		out := run(cmd, "--as", id)
		if !strings.Contains(out, "held-mail obstruction") || !strings.Contains(out, ".claimed") || !strings.Contains(out, "not a directory") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}
	vendor := "test"
	_, err := op.Register(h.cfg, op.Context{ActorID: "aa-large"}, op.RegisterReq{Vendor: &vendor, Host: strings.Repeat("z", 66<<10)}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if out := run("doctor", "--as", id); !strings.Contains(out, "held state unknown: the hub truncated") {
		t.Fatal(out)
	}
}
