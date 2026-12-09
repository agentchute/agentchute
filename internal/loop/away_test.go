package loop

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestAwayRetirementRequiresProvenAbandonment(t *testing.T) {
	cfg := newLeaseTestConfig(t)
	const id = "alice"
	seedSweepRegistration(t, cfg, id, time.Now())
	if err := UpdateAwayAddress(cfg, id, true); err == nil {
		t.Fatal("retired an ordinary address")
	}
	if err := UpdateAwayAddress(cfg, id, false); err != nil {
		t.Fatal(err)
	}
	lease, err := AcquireServeLease(cfg, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := UpdateAwayAddress(cfg, id, true); err == nil {
		t.Fatal("retired a live lease")
	}
	c, err := ReadServeClaim(cfg, id)
	if err != nil {
		t.Fatal(err)
	}
	c.LastSeen = time.Now().Add(-time.Hour)
	writeClaim(t, cfg, c)
	if err := UpdateAwayAddress(cfg, id, true); err == nil {
		t.Fatal("retired a paused local process")
	}
	if err := os.WriteFile(claimPath(cfg, id), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := UpdateAwayAddress(cfg, id, true); err == nil {
		t.Fatal("retired with an unreadable claim")
	}
	c.BootRef = "previous-boot"
	withBootRef(t, "current-boot")
	localHost := c.Host
	c.Host = localHost + "-other"
	writeClaim(t, cfg, c)
	if err := UpdateAwayAddress(cfg, id, true); err == nil {
		t.Fatal("retired a stale claim from another host")
	}
	c.Host = localHost
	c.LastSeen = time.Now()
	writeClaim(t, cfg, c)
	if err := UpdateAwayAddress(cfg, id, true); err == nil {
		t.Fatal("retired a fresh claim from a previous boot")
	}
	c.LastSeen = time.Now().Add(-time.Hour)
	writeClaim(t, cfg, c)
	if err := UpdateAwayAddress(cfg, id, true); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFence(cfg, id, lease.Token); !errors.Is(err, ErrFenced) {
		t.Fatalf("old lease after retirement: %v", err)
	}
}

func TestMarkedDeliveryUsesLockedObservation(t *testing.T) {
	cfg := newSeqTestConfig(t)
	mkFreshRecipient(t, cfg, "bob")
	if err := UpdateAwayAddress(cfg, "bob", false); err != nil {
		t.Fatal(err)
	}
	seen := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	afterRecipientLockHook = func() {
		reg, err := ReadRegistration(cfg.AgentRegistrationPath("bob"))
		if err != nil {
			t.Fatal(err)
		}
		reg.LastSeen = seen
		if err := WriteRegistration(cfg.AgentRegistrationPath("bob"), reg); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { afterRecipientLockHook = nil })
	var observed RecipientReachability
	_, committed, err := SendTsMessageObserved(cfg, "alice", "bob", []byte("mail"), "", &observed)
	if err != nil || !committed || observed.Fresh || !observed.AcceptAway || !observed.LastSeen.Equal(seen) {
		t.Fatalf("delivery: committed=%v observation=%+v err=%v", committed, observed, err)
	}
}

func TestAwayMarkBetweenSweepScanAndRemoval(t *testing.T) {
	cfg := newLeaseTestConfig(t)
	now := time.Now()
	seedSweepRegistration(t, cfg, "reviewer", now.Add(-2*time.Hour))
	afterSweepScanHook = func() {
		if err := UpdateAwayAddress(cfg, "reviewer", false); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { afterSweepScanHook = nil })
	swept, err := SweepStaleRegistrations(cfg, "other", now)
	if err != nil || len(swept) != 0 {
		t.Fatalf("sweep raced with marking: %v, %v", swept, err)
	}
	reg, err := ReadRegistration(cfg.AgentRegistrationPath("reviewer"))
	if err != nil || !reg.AcceptAway {
		t.Fatalf("marked row after sweep: %+v, %v", reg, err)
	}
}
