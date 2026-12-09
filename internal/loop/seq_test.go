package loop

import (
	"path/filepath"
	"testing"
	"time"
)

func newSeqTestConfig(t *testing.T) *Config {
	t.Helper()
	root := t.TempDir()
	return &Config{
		ControlRepo: root,
		LoopDir:     filepath.Join(root, ".agentchute", "loop"),
		Vendor:      "agentchute",
	}
}

// mkInbox creates the recipient's inbox dir (writeTsMessage requires it to
// exist).
func mkInbox(t *testing.T, cfg *Config, to string) {
	t.Helper()
	if err := ensurePrivateDir(cfg.AgentInboxDir(to)); err != nil {
		t.Fatalf("mkInbox %s: %v", to, err)
	}
}

// mkFreshRecipient creates to's inbox dir AND a fresh registration row. B3's
// DeliverUnderRecipientLock requires the registration to consider `to`
// reachable; tests that exercise the full mint-then-deliver path need this.
// Tests that call writeTsMessage or MintSendStamp directly (bypassing
// delivery's enforcement by design) keep using the plain mkInbox.
func mkFreshRecipient(t *testing.T, cfg *Config, to string) {
	t.Helper()
	mkInbox(t, cfg, to)
	reg := &Registration{
		AgentID:     to,
		Vendor:      "agentchute",
		ControlRepo: cfg.ControlRepo,
		LastSeen:    time.Now().UTC(),
	}
	if err := WriteRegistration(cfg.AgentRegistrationPath(to), reg); err != nil {
		t.Fatalf("mkFreshRecipient %s: %v", to, err)
	}
}
