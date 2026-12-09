package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
	"github.com/agentchute/agentchute/internal/op"
)

func TestAwayAddressSurvivesBootAndAcceptsMail(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		seen := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
		backdateRegistration(t, cfg, "bob", seen)
		if err := cmdRegister([]string{"--as", "bob", "--mark-away"}); err != nil {
			t.Fatal(err)
		}
		if err := cmdBoot([]string{"--as", "alice", "--quiet"}); err != nil {
			t.Fatal(err)
		}
		out, err := captureStdout(t, func() error {
			return cmdSend([]string{"--from", "alice", "--to", "bob", "--body", "deferred review"})
		})
		if err != nil || !strings.Contains(out, "mailbox that may be unattended") || !strings.Contains(out, seen.Format(time.RFC3339)) {
			t.Fatalf("send to away address: %q, %v", out, err)
		}
		out, err = captureStdout(t, func() error { return cmdStatus([]string{"--as", "alice"}) })
		if err != nil || statusColumnValue(t, out, "STATUS", "bob") != "away" {
			t.Fatalf("status: %q, %v", out, err)
		}
		var mail bytes.Buffer
		if err := checkTo([]string{"--as", "bob"}, &mail); err != nil || !strings.Contains(mail.String(), "deferred review") {
			t.Fatalf("claim while away: %q, %v", mail.String(), err)
		}
		if err := cmdSend([]string{"--from", "bob", "--to", "alice", "--body", "reply"}); err != nil {
			t.Fatalf("send while away: %v", err)
		}
		if err := cmdBoot([]string{"--as", "bob", "--quiet"}); err != nil && !errors.Is(err, errBlocked) {
			t.Fatalf("boot with held mail: %v", err)
		}
		reg, err := loop.ReadRegistration(cfg.AgentRegistrationPath("bob"))
		if err != nil || !reg.AcceptAway || !reg.LastSeen.After(seen) {
			t.Fatalf("boot did not refresh the marked row: %+v, %v", reg, err)
		}
		out, err = captureStdout(t, func() error { return cmdStatus([]string{"--as", "alice"}) })
		if err != nil || statusColumnValue(t, out, "STATUS", "bob") != "fresh" {
			t.Fatalf("status after boot: %q, %v", out, err)
		}
	})
}

func TestAwayMarkOnFreshAddressKeepsOrdinarySendConfirmation(t *testing.T) {
	root, _ := setupConsumeFixture(t)
	withCwd(t, root, func() {
		if err := cmdRegister([]string{"--as", "bob", "--mark-away"}); err != nil {
			t.Fatal(err)
		}
		args := []string{"--from", "alice", "--to", "bob", "--body", "review"}
		out, err := captureStdout(t, func() error { return cmdSend(args) })
		if err != nil || !strings.HasPrefix(out, "Sent ") {
			t.Fatalf("fresh marked address: %q, %v", out, err)
		}
		out, err = captureStdout(t, func() error { return cmdSend(append(args, "--json")) })
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(out), &fields); err != nil {
			t.Fatal(err)
		}
		if fields["filename"] == nil || fields["mailbox_may_be_unattended"] != nil || fields["away_last_seen"] != nil {
			t.Fatalf("unexpected fresh send confirmation: %s", out)
		}
	})
}

func TestAwayRetirementKeepsMailForDeliberateReenrollment(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		if err := cmdRegister([]string{"--as", "bob", "--mark-away"}); err != nil {
			t.Fatal(err)
		}
		held, heldBody := completionSend(t, cfg, "held review")
		if err := checkTo([]string{"--as", "bob"}, io.Discard); err != nil {
			t.Fatal(err)
		}
		waiting, waitingBody := completionSend(t, cfg, "waiting review")
		if err := cmdRegister([]string{"--as", "bob", "--retire-away"}); err != nil {
			t.Fatal(err)
		}
		if err := op.SendPreflight(cfg, op.Context{ActorID: "alice"}, "bob"); !errors.Is(err, op.ErrRecipientUnknown) {
			t.Fatalf("send to retired address: %v", err)
		}
		if _, err := os.Stat(cfg.AgentRegistrationPath("bob")); !os.IsNotExist(err) {
			t.Fatalf("retired registration: %v", err)
		}
		if got := completionLocation(t, cfg, held, heldBody); got != "claimed" {
			t.Fatalf("previously held message: %s", got)
		}
		if got := completionLocation(t, cfg, waiting, waitingBody); got != "raw" {
			t.Fatalf("previously waiting message: %s", got)
		}
		if err := cmdRegister([]string{"--as", "bob", "--vendor", "openai"}); err != nil {
			t.Fatal(err)
		}
		var mail bytes.Buffer
		if err := checkTo([]string{"--as", "bob"}, &mail); err != nil {
			t.Fatal(err)
		}
		for _, original := range []string{held.Filename, waiting.Filename} {
			if !strings.Contains(mail.String(), original) {
				t.Fatalf("re-enrollment did not receive %s", original)
			}
		}
	})
}

func TestAwayRetirementFencesDelayedTurnEndAfterLeaseRelease(t *testing.T) {
	root, cfg := setupConsumeFixture(t)
	withCwd(t, root, func() {
		if err := cmdRegister([]string{"--as", "bob", "--mark-away"}); err != nil {
			t.Fatal(err)
		}
		lease := completionLease(t, cfg)
		if err := loop.ReleaseLease(lease); err != nil {
			t.Fatal(err)
		}
		if err := cmdRegister([]string{"--as", "bob", "--retire-away"}); err != nil {
			t.Fatal(err)
		}
		_, stderr, err := captureStdoutStderr(t, func() error {
			return cmdTurnEnd([]string{"--as", "bob", "--vendor", "openai", "--json"})
		})
		if !errors.Is(err, errBlocked) || !strings.Contains(stderr, loop.ErrFenced.Error()) {
			t.Fatalf("delayed stop: %v, %s", err, stderr)
		}
		if _, err := os.Stat(cfg.AgentRegistrationPath("bob")); !os.IsNotExist(err) {
			t.Fatalf("delayed stop restored the registration: %v", err)
		}
	})
}

func TestAwayHubRegisterPreservesMarkAndSendConfirmsDelivery(t *testing.T) {
	h := newWI57Harness(t, "runner", "test")
	if err := loop.UpdateAwayAddress(h.cfg, h.agent, false); err != nil {
		t.Fatal(err)
	}
	_, _, err := h.capture(t, func() error {
		return cmdRegister([]string{"--as", h.agent, "--control-repo", h.remote.URL})
	})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := loop.ReadRegistration(h.cfg.AgentRegistrationPath(h.agent))
	if err != nil || !reg.AcceptAway {
		t.Fatalf("authoritative hub row: %+v, %v", reg, err)
	}
	writeWI57Registration(t, h.cfg, "away", "test", "fixture", time.Now().Add(-2*time.Hour))
	if err := loop.UpdateAwayAddress(h.cfg, "away", false); err != nil {
		t.Fatal(err)
	}
	out, _, err := h.capture(t, func() error {
		return cmdSend([]string{"--from", h.agent, "--to", "away", "--body", "remote handoff", "--control-repo", h.remote.URL})
	})
	if err != nil || !strings.Contains(out, "Sent ") || countMessageFiles(t, h.cfg.AgentInboxDir("away")) != 1 {
		t.Fatalf("SSH confirmation: %q, %v", out, err)
	}
}
