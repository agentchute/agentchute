package loop

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// owed.go — the ASKER-OWNED obligation ledger, the SOLE reply-obligation
// mechanism (v0.9.0 `.owed` redesign; protocol-v2 TEAM-DECISION §3).
//
// The reply obligation is asker-owned only: "I am owed a reply to this committed
// delivery identity from <recipient> by <T>." Held as an asker-LOCAL `.owed` ledger
// (single-writer, atomic rename). The gate reads ONLY its own `.owed`; it never
// scans peers. It is NON-BLOCKING: an outstanding/expired obligation surfaces as
// a gate WARNING, never a finish blocker.
//
// v0.9.0 subtraction: the recipient-side pending-reply ledger AND the `defer`
// command were REMOVED. Recipients are NEVER blocked at finish by a
// reply_required message — delivery is best-effort pull, with no forcing
// function once delivered. Reply obligations live exclusively on the asker side.
//
// A dead recipient still surfaces TWICE OVER — the asker's expired obligation
// (here) AND the recipient's own stale registration age (v2.5 plan B5: `.live`
// is deleted; presence is registration `last_seen` age plus a live serve
// claim) — so the asker never waits on a corpse.
//
// KEY: the primary key is the trusted committed message identity.
// From == the asker (== the ledger owner); To == the recipient the asker is
// owed a reply by.

// MaxOwedLedgerBytes caps the on-disk `.owed` file (refuses runaway/hand-corrupted state).
const MaxOwedLedgerBytes = 4 << 20

// ReplyOwedDeadline is the default age after which an unanswered asker obligation
// is reported as EXPIRED — the asker-side dead-recipient signal the gate surfaces
// (non-blocking). Aligned with the gate's StaleRegThreshold (30m) so a recipient
// that has gone stale and one that has missed a reply deadline read as urgent on
// the same horizon. send --ask records `now + ReplyOwedDeadline` unless overridden
// by --reply-by.
const ReplyOwedDeadline = 30 * time.Minute

// OwedEntry is one outstanding obligation. From=asker (ledger owner),
// To=recipient owing the reply; Stamp and Suffix identify the delivery.
type OwedEntry struct {
	To         string    `json:"to"`
	From       string    `json:"from"`
	Stamp      string    `json:"stamp"`
	Suffix     string    `json:"suffix"`
	By         time.Time `json:"by"` // deadline; By < now => expired (dead-recipient signal).
	RecordedAt time.Time `json:"recorded_at"`
}

// Key returns the committed delivery identity this obligation is keyed on.
func (e OwedEntry) Key() TsID {
	return TsID{To: e.To, From: e.From, Stamp: e.Stamp, Suffix: e.Suffix}
}

// MatchesRef reports whether this entry is keyed by the supplied identity.
func (e OwedEntry) MatchesRef(key TsID) bool {
	return e.Key().Equal(key)
}

// OwedLedger separates active obligations from records awaiting explicit cleanup.
type OwedLedger struct {
	Owed    []OwedEntry
	Retired []RetiredOwedEntry
}

// RetiredOwedEntry keeps the original JSON until the asker applies clean --owed.
type RetiredOwedEntry struct {
	Ref string
	raw json.RawMessage
}

// RetiredOwedWarning reports sequence-only obligations to the ledger owner.
func RetiredOwedWarning(count int) string {
	return fmt.Sprintf("%d retired sequence-number reply obligation(s) remain in the ledger. Run agentchute clean --owed to preview removal.", count)
}

// owedPath returns the asker's `.owed` ledger path (asker-owned, under the
// asker's private state dir, serialized by withAgentLock(asker)).
func owedPath(cfg *Config, asker string) string {
	return filepath.Join(cfg.AgentStateDir(asker), "owed.json")
}

// LoadOwedLedger retains sequence-only records separately for cleanup. A missing file is not an error
// (returns an empty ledger). Parse errors, oversized files, and NON-CANONICAL
// entries are surfaced — defense-in-depth so a hand-edited/peer-corrupted state
// file cannot reach the gate with a path-escaping or unclearable value.
func LoadOwedLedger(cfg *Config, asker string) (*OwedLedger, error) {
	if err := ValidateAgentID(asker); err != nil {
		return nil, err
	}
	path := owedPath(cfg, asker)
	data, err := ReadFileLimit(path, MaxOwedLedgerBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &OwedLedger{Owed: []OwedEntry{}}, nil
		}
		return nil, fmt.Errorf("read owed ledger %s: %w", path, err)
	}
	if len(data) == 0 {
		return &OwedLedger{Owed: []OwedEntry{}}, nil
	}
	var file struct {
		Owed []json.RawMessage `json:"owed"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse owed ledger %s: %w", path, err)
	}
	ledger := OwedLedger{Owed: make([]OwedEntry, 0, len(file.Owed))}
	for i, raw := range file.Owed {
		var row struct {
			OwedEntry
			Seq uint64 `json:"seq"`
		}
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, fmt.Errorf("parse owed ledger %s: entry %d: %w", path, i, err)
		}
		if row.Seq > 0 && row.Stamp == "" && row.Suffix == "" &&
			ValidateAgentID(row.To) == nil && row.From == asker {
			ref := fmt.Sprintf("to-%s_from-%s_seq-%020d", row.To, row.From, row.Seq)
			ledger.Retired = append(ledger.Retired, RetiredOwedEntry{Ref: ref, raw: raw})
			continue
		}
		if err := row.Key().Validate(); err != nil {
			return nil, fmt.Errorf("parse owed ledger %s: entry %d: %w", path, i, err)
		}
		ledger.Owed = append(ledger.Owed, row.OwedEntry)
	}
	return &ledger, nil
}

// SaveOwedLedger writes the ledger atomically (single-writer, atomic rename).
func SaveOwedLedger(cfg *Config, asker string, ledger *OwedLedger) error {
	if err := ValidateAgentID(asker); err != nil {
		return err
	}
	if ledger == nil {
		return fmt.Errorf("SaveOwedLedger: ledger is nil")
	}
	rows := make([]any, 0, len(ledger.Owed)+len(ledger.Retired))
	for _, e := range ledger.Owed {
		rows = append(rows, e)
	}
	for _, e := range ledger.Retired {
		rows = append(rows, e.raw)
	}
	data, err := json.MarshalIndent(struct {
		Owed []any `json:"owed"`
	}{rows}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal owed ledger: %w", err)
	}
	data = append(data, '\n')
	return atomicWriteFile(owedPath(cfg, asker), data)
}

// RecordOwed records an obligation when asker sends a reply_required message
// keyed by the committed identity. Re-recording the same key is a no-op.
// Runs under withAgentLock(asker). `now` is injectable for deterministic
// recorded_at.
func RecordOwed(cfg *Config, asker string, key TsID, by, now time.Time) error {
	if err := ValidateAgentID(asker); err != nil {
		return err
	}
	if err := key.Validate(); err != nil {
		return fmt.Errorf("RecordOwed: %w", err)
	}
	if key.From != asker {
		return fmt.Errorf("RecordOwed: key.From %q must equal asker %q (the ledger owner)", key.From, asker)
	}
	return withAgentLock(cfg, asker, func() error {
		ledger, err := LoadOwedLedger(cfg, asker)
		if err != nil {
			return err
		}
		for _, e := range ledger.Owed {
			if e.MatchesRef(key) {
				return nil // idempotent: obligation already recorded.
			}
		}
		ledger.Owed = append(ledger.Owed, OwedEntry{
			To:         key.To,
			From:       key.From,
			Stamp:      key.Stamp,
			Suffix:     key.Suffix,
			By:         by.UTC(),
			RecordedAt: now.UTC(),
		})
		return SaveOwedLedger(cfg, asker, ledger)
	})
}

// ClearOwed discharges the obligation keyed by the committed identity.
// A non-matching key removes nothing. Clearing an absent key is idempotent.
func ClearOwed(cfg *Config, asker string, key TsID) error {
	if err := ValidateAgentID(asker); err != nil {
		return err
	}
	return withAgentLock(cfg, asker, func() error {
		ledger, err := LoadOwedLedger(cfg, asker)
		if err != nil {
			return err
		}
		kept := make([]OwedEntry, 0, len(ledger.Owed))
		removed := false
		for _, e := range ledger.Owed {
			if e.MatchesRef(key) {
				removed = true
				continue
			}
			kept = append(kept, e)
		}
		if !removed {
			return nil // nothing matched — leave the ledger untouched.
		}
		ledger.Owed = kept
		return SaveOwedLedger(cfg, asker, ledger)
	})
}

// ExpiredOwed returns the obligations whose deadline has passed (By < now) — the
// asker-side dead-recipient signal the gate surfaces. Pure; copies out.
func (l *OwedLedger) ExpiredOwed(now time.Time) []OwedEntry {
	out := make([]OwedEntry, 0)
	for _, e := range l.Owed {
		if e.By.UTC().Before(now.UTC()) {
			out = append(out, e)
		}
	}
	return out
}

// OutstandingOwed returns every obligation still on the ledger (a reply has not
// been observed yet). Pure; copies out.
func (l *OwedLedger) OutstandingOwed() []OwedEntry {
	out := make([]OwedEntry, len(l.Owed))
	copy(out, l.Owed)
	return out
}
