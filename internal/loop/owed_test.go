package loop

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newOwedTestConfig(t *testing.T) *Config {
	t.Helper()
	root := t.TempDir()
	return &Config{
		ControlRepo: root,
		LoopDir:     filepath.Join(root, ".agentchute", "loop"),
		Vendor:      "agentchute",
	}
}

func TestLoadOwedLedgerMissingReturnsEmpty(t *testing.T) {
	cfg := newOwedTestConfig(t)
	ledger, err := LoadOwedLedger(cfg, "alice")
	if err != nil {
		t.Fatalf("LoadOwedLedger: %v", err)
	}
	if ledger == nil || len(ledger.Owed) != 0 {
		t.Fatalf("want empty ledger, got %+v", ledger)
	}
}

func TestRecordThenClearOnMatchingReply(t *testing.T) {
	cfg := newOwedTestConfig(t)
	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)
	key := fixtureMessageID("bob", "alice", 1)

	if err := RecordOwed(cfg, "alice", key, now.Add(time.Hour), now); err != nil {
		t.Fatalf("RecordOwed: %v", err)
	}
	ledger, _ := LoadOwedLedger(cfg, "alice")
	if len(ledger.OutstandingOwed()) != 1 {
		t.Fatalf("want 1 outstanding, got %d", len(ledger.OutstandingOwed()))
	}

	// Clear on a matching in_reply_to (same key) discharges the obligation.
	if err := ClearOwed(cfg, "alice", key); err != nil {
		t.Fatalf("ClearOwed: %v", err)
	}
	ledger, _ = LoadOwedLedger(cfg, "alice")
	if len(ledger.OutstandingOwed()) != 0 {
		t.Fatalf("want 0 after clear, got %d", len(ledger.OutstandingOwed()))
	}
}

func TestRecordThenClearTimestampIdentity(t *testing.T) {
	cfg := newOwedTestConfig(t)
	now := time.Date(2026, 7, 30, 18, 24, 15, 0, time.UTC)
	key := TsID{
		To:     "bob",
		From:   "alice",
		Stamp:  "20260730T182415123456Z",
		Suffix: testTsSuffix,
	}

	if err := RecordOwed(cfg, "alice", key, now.Add(time.Hour), now); err != nil {
		t.Fatalf("RecordOwed: %v", err)
	}
	ledger, err := LoadOwedLedger(cfg, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Owed) != 1 || !ledger.Owed[0].MatchesRef(key) {
		t.Fatalf("timestamp obligation = %+v, want key %+v", ledger.Owed, key)
	}
	if got := ledger.Owed[0].Key().RefString(); got != key.RefString() {
		t.Fatalf("rendered timestamp ref = %q, want %q", got, key.RefString())
	}

	if err := ClearOwed(cfg, "alice", key); err != nil {
		t.Fatalf("ClearOwed: %v", err)
	}
	ledger, err = LoadOwedLedger(cfg, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Owed) != 0 {
		t.Fatalf("timestamp obligation remained after clear: %+v", ledger.Owed)
	}
}

func TestRecordOwedRejectsFilenameTsIDUntilRecipientIsSet(t *testing.T) {
	cfg := newOwedTestConfig(t)
	now := time.Now()
	id, ok := ParseTsFilename("20260730T182415123456Z_from-alice_r" + testTsSuffix + ".md")
	if !ok {
		t.Fatal("ParseTsFilename failed")
	}
	if id.To != "" {
		t.Fatalf("filename-derived TsID.To = %q, want empty", id.To)
	}
	if err := RecordOwed(cfg, "alice", id, now.Add(time.Hour), now); err == nil {
		t.Fatal("RecordOwed accepted filename-derived TsID without setting To")
	}

	id.To = "bob"
	if err := RecordOwed(cfg, "alice", id, now.Add(time.Hour), now); err != nil {
		t.Fatalf("RecordOwed rejected TsID after setting To: %v", err)
	}
}

func TestClearNonMatchingLeavesObligation(t *testing.T) {
	cfg := newOwedTestConfig(t)
	now := time.Now()
	key := fixtureMessageID("bob", "alice", 1)
	if err := RecordOwed(cfg, "alice", key, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	// A non-matching in_reply_to (different seq) must NOT clear it.
	if err := ClearOwed(cfg, "alice", fixtureMessageID("bob", "alice", 99)); err != nil {
		t.Fatal(err)
	}
	ledger, _ := LoadOwedLedger(cfg, "alice")
	if len(ledger.OutstandingOwed()) != 1 {
		t.Fatalf("non-matching clear must leave obligation; got %d", len(ledger.OutstandingOwed()))
	}
	// Different recipient (To) also must not clear.
	if err := ClearOwed(cfg, "alice", fixtureMessageID("carol", "alice", 1)); err != nil {
		t.Fatal(err)
	}
	ledger, _ = LoadOwedLedger(cfg, "alice")
	if len(ledger.OutstandingOwed()) != 1 {
		t.Fatalf("different-To clear must leave obligation; got %d", len(ledger.OutstandingOwed()))
	}
}

func TestExpiredOwedSurfacesDeadRecipient(t *testing.T) {
	cfg := newOwedTestConfig(t)
	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)
	// Deadline already in the past relative to "now+2h".
	key := fixtureMessageID("bob", "alice", 1)
	if err := RecordOwed(cfg, "alice", key, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	ledger, _ := LoadOwedLedger(cfg, "alice")

	// Before deadline: not expired.
	if got := ledger.ExpiredOwed(now.Add(30 * time.Minute)); len(got) != 0 {
		t.Fatalf("pre-deadline expired = %d, want 0", len(got))
	}
	// Past deadline: surfaces as the asker's expired obligation (dead recipient).
	exp := ledger.ExpiredOwed(now.Add(2 * time.Hour))
	if len(exp) != 1 {
		t.Fatalf("post-deadline expired = %d, want 1", len(exp))
	}
	if !exp[0].Key().Equal(key) {
		t.Fatalf("expired key = %+v, want %+v", exp[0].Key(), key)
	}
}

func TestRecordOwedIdempotentOnSameKey(t *testing.T) {
	cfg := newOwedTestConfig(t)
	now := time.Now()
	key := fixtureMessageID("bob", "alice", 1)
	for i := 0; i < 3; i++ {
		if err := RecordOwed(cfg, "alice", key, now.Add(time.Hour), now); err != nil {
			t.Fatalf("RecordOwed #%d: %v", i, err)
		}
	}
	ledger, _ := LoadOwedLedger(cfg, "alice")
	if len(ledger.OutstandingOwed()) != 1 {
		t.Fatalf("idempotent re-record: got %d entries, want 1", len(ledger.OutstandingOwed()))
	}
}

func TestSaveOwedLedgerRoundTrips(t *testing.T) {
	cfg := newOwedTestConfig(t)
	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC).UTC()
	in := &OwedLedger{Owed: []OwedEntry{
		{To: "bob", From: "alice", Stamp: "20260730T182415123457Z", Suffix: testTsSuffix, By: now.Add(time.Hour), RecordedAt: now},
		{To: "carol", From: "alice", Stamp: "20260730T182415123456Z", Suffix: testTsSuffix, By: now.Add(2 * time.Hour), RecordedAt: now},
	}}
	if err := SaveOwedLedger(cfg, "alice", in); err != nil {
		t.Fatalf("SaveOwedLedger: %v", err)
	}
	out, err := LoadOwedLedger(cfg, "alice")
	if err != nil {
		t.Fatalf("LoadOwedLedger: %v", err)
	}
	if len(out.Owed) != 2 {
		t.Fatalf("round-trip count = %d, want 2", len(out.Owed))
	}
	if out.Owed[0].To != "bob" || out.Owed[0].Key() != in.Owed[0].Key() || !out.Owed[0].By.Equal(now.Add(time.Hour)) {
		t.Fatalf("entry 0 mismatch: %+v", out.Owed[0])
	}
	if out.Owed[1].To != "carol" || out.Owed[1].Stamp != "20260730T182415123456Z" || out.Owed[1].Suffix != testTsSuffix {
		t.Fatalf("entry 1 mismatch: %+v", out.Owed[1])
	}
}

func TestLoadOwedLedgerRejectsCorrupt(t *testing.T) {
	cfg := newOwedTestConfig(t)
	// Not valid JSON.
	if err := atomicWriteFile(owedPath(cfg, "alice"), []byte("{not json")); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOwedLedger(cfg, "alice"); err == nil {
		t.Fatal("corrupt JSON must be rejected on load")
	}
}

func TestLoadOwedLedgerRejectsMalformedEntries(t *testing.T) {
	for _, row := range []string{
		`{"to":"../evil","from":"alice","stamp":"20260730T182415123456Z","suffix":"9f2c04aa71de4b02b6d1c33f08e95a17"}`,
		`{"to":"bob","from":"alice","stamp":"20260730T182415123456Z"}`,
		`{"to":"bob","from":"alice","seq":1,"suffix":"9f2c04aa71de4b02b6d1c33f08e95a17"}`,
		`{"to":"../bad","from":"alice","seq":1}`,
		`{"to":"bob","from":"../bad","seq":1}`,
		`{"to":"bob","from":"alice","seq":0}`,
		`{"to":"bob","from":"alice","seq":-1}`,
		`{"to":"bob","from":"alice","seq":1,"by":"bad date"}`,
	} {
		cfg := newOwedTestConfig(t)
		data := []byte(`{"owed":[{"to":"bob","from":"alice","seq":2},` + row + `]}`)
		path := owedPath(cfg, "alice")
		if err := atomicWriteFile(path, data); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOwedLedger(cfg, "alice"); err == nil {
			t.Errorf("loaded malformed row %s", row)
		}
		now := time.Now()
		if err := RecordOwed(cfg, "alice", fixtureMessageID("bob", "alice", 1), now.Add(time.Hour), now); err == nil {
			t.Errorf("recorded an ask beside malformed row %s", row)
		}
		raw, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(raw, data) {
			t.Fatalf("ledger changed: %q, %v", raw, err)
		}
	}
}

func TestRecordOwedRejectsForeignAsker(t *testing.T) {
	cfg := newOwedTestConfig(t)
	now := time.Now()
	// key.From must equal the ledger owner (asker).
	if err := RecordOwed(cfg, "alice", fixtureMessageID("bob", "mallory", 1), now.Add(time.Hour), now); err == nil {
		t.Fatal("RecordOwed must reject key.From != asker")
	}
}
