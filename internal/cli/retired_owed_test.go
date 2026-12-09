package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentchute/agentchute/internal/loop"
)

const retiredRef = "to-codex_from-claude-code_seq-00000000000000000007"

func seedMixedOwedLedger(t *testing.T, cfg *loop.Config) string {
	t.Helper()
	path := filepath.Join(cfg.AgentStateDir("claude-code"), "owed.json")
	mustWrite(t, path, []byte(`{"owed":[
        {"to":"codex","from":"claude-code","seq":7,"by":"2099-01-01T00:00:00Z","detail":"original record"},
        {"to":"codex","from":"claude-code","seq":8,"by":"2000-01-01T00:00:00Z"},
        {"to":"codex","from":"claude-code","stamp":"20260730T182415123456Z","suffix":"00000000000000000000000000000001","by":"2099-01-01T00:00:00Z"},
        {"to":"codex","from":"claude-code","stamp":"20260730T182415123456Z","suffix":"00000000000000000000000000000002","by":"2000-01-01T00:00:00Z"}
    ]}`))
	return path
}

func TestMixedOwedRead(t *testing.T) {
	root, cfg := setupSendFixture(t)
	path := seedMixedOwedLedger(t, cfg)
	before := mustRead(t, path)
	ledger, err := loop.LoadOwedLedger(cfg, "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Owed) != 2 || len(ledger.Retired) != 2 || ledger.Retired[0].Ref != retiredRef {
		t.Fatalf("unexpected ledger: %+v", ledger)
	}
	withCwd(t, root, func() {
		for _, cmd := range []func() error{
			func() error { return cmdPending([]string{"--as", "claude-code"}) },
			func() error { return cmdGate([]string{"--as", "claude-code", "--before", "finish"}) },
			func() error { return cmdCheck([]string{"--as", "claude-code"}) },
		} {
			out, stderr, err := captureStdoutStderr(t, cmd)
			if err != nil || !strings.Contains(out+stderr, "2 retired sequence-number") {
				t.Fatalf("missing count or warning: %s %s, %v", out, stderr, err)
			}
		}
	})
	if !bytes.Equal(before, mustRead(t, path)) {
		t.Fatal("reading rewrote the ledger")
	}
}

func TestSendAskWithRetiredOwed(t *testing.T) {
	root, cfg := setupSendFixture(t)
	path := seedMixedOwedLedger(t, cfg)
	var sent sendResult
	withCwd(t, root, func() {
		out, stderr, err := captureStdoutStderr(t, func() error {
			return cmdSend([]string{"--from", "claude-code", "--to", "codex", "--body", "reply requested", "--ask", "--json"})
		})
		if err != nil || stderr != "" {
			t.Fatalf("send: %v, stderr %q", err, stderr)
		}
		if err := json.Unmarshal([]byte(out), &sent); err != nil {
			t.Fatal(err)
		}
	})
	msgs, err := loop.ListInboxMessages(cfg.AgentInboxDir("codex"))
	if err != nil || len(msgs) != 1 || msgs[0].Filename != sent.Filename {
		t.Fatalf("delivery: %+v, %v", msgs, err)
	}
	ledger, err := loop.LoadOwedLedger(cfg, "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Owed) != 3 || ledger.Owed[2].Key().Filename() != sent.Filename || len(ledger.Retired) != 2 || ledger.Retired[0].Ref != retiredRef {
		t.Fatalf("ledger after ask: %+v", ledger)
	}
	if err := loop.ClearOwed(cfg, "claude-code", ledger.Owed[2].Key()); err != nil {
		t.Fatal(err)
	}
	ledger, err = loop.LoadOwedLedger(cfg, "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Owed) != 2 || len(ledger.Retired) != 2 || !bytes.Contains(mustRead(t, path), []byte("original record")) {
		t.Fatalf("ledger after clear: %+v", ledger)
	}
}

func TestCleanOwedWithRetiredEntries(t *testing.T) {
	root, cfg := setupSendFixture(t)
	path := seedMixedOwedLedger(t, cfg)
	before := mustRead(t, path)
	ledger, err := loop.LoadOwedLedger(cfg, "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	keep, expired := ledger.Owed[0].Key(), ledger.Owed[1].Key()
	withCwd(t, root, func() {
		args := []string{"--as", "claude-code", "--owed"}
		out, err := captureStdout(t, func() error { return cmdClean(args) })
		if err != nil || !strings.Contains(out, "would prune 1 expired and 2 retired") || !strings.Contains(out, retiredRef) || !strings.Contains(out, expired.RefString()) || strings.Contains(out, keep.RefString()) {
			t.Fatalf("cleanup plan: %q, %v", out, err)
		}
		if !bytes.Equal(before, mustRead(t, path)) {
			t.Fatal("preview rewrote the ledger")
		}
		out, err = captureStdout(t, func() error { return cmdClean(append(args, "--yes")) })
		if err != nil || !strings.Contains(out, "pruned 1 expired and 2 retired") || !strings.Contains(out, retiredRef) || !strings.Contains(out, expired.RefString()) {
			t.Fatalf("cleanup result: %q, %v", out, err)
		}
	})
	ledger, err = loop.LoadOwedLedger(cfg, "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Owed) != 1 || ledger.Owed[0].Key() != keep || len(ledger.Retired) != 0 {
		t.Fatalf("ledger after cleanup: %+v", ledger)
	}
}

func TestCleanOwedWithOnlyRetiredEntries(t *testing.T) {
	root, cfg := setupSendFixture(t)
	path := filepath.Join(cfg.AgentStateDir("claude-code"), "owed.json")
	mustWrite(t, path, []byte(`{"owed":[{"to":"codex","from":"claude-code","seq":7}]}`))
	withCwd(t, root, func() {
		out, err := captureStdout(t, func() error {
			return cmdClean([]string{"--as", "claude-code", "--owed", "--yes"})
		})
		if err != nil || !strings.Contains(out, retiredRef) {
			t.Fatalf("cleanup: %s, %v", out, err)
		}
	})
	ledger, err := loop.LoadOwedLedger(cfg, "claude-code")
	if err != nil || len(ledger.Owed) != 0 || len(ledger.Retired) != 0 {
		t.Fatalf("ledger after cleanup: %+v, %v", ledger, err)
	}
}

func TestCleanOwedPreservesMalformedLedger(t *testing.T) {
	root, cfg := setupSendFixture(t)
	path := filepath.Join(cfg.AgentStateDir("claude-code"), "owed.json")
	original := []byte(`{"owed":[{"to":"codex","from":"claude-code","seq":7},{"to":"codex","from":"claude-code","suffix":"broken"}]}`)
	mustWrite(t, path, original)
	withCwd(t, root, func() {
		if err := cmdClean([]string{"--owed", "--yes", "--as", "claude-code"}); err == nil {
			t.Fatal("cleanup accepted a malformed ledger")
		}
	})
	if !bytes.Equal(original, mustRead(t, path)) {
		t.Fatal("cleanup rewrote a malformed ledger")
	}
}
