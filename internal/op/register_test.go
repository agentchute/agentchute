package op

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

func TestRegisterWritesTheRowAtTheInjectedInstant(t *testing.T) {
	cfg := newPool(t)
	now := time.Now().UTC().Add(-3 * time.Minute).Truncate(time.Second)
	vendor := "anthropic"

	resp, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{Vendor: &vendor, Host: "box-1"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ExistingFound || !resp.Refreshed {
		t.Fatalf("resp = %+v, want a fresh write reported as refreshed", resp)
	}
	if !resp.Reg.LastSeen.Equal(now) {
		t.Fatalf("last_seen = %s, want the injected instant %s", resp.Reg.LastSeen, now)
	}
	if resp.ResolvedHost != "box-1" || resp.Reg.Host != "box-1" {
		t.Fatalf("resp = %+v, want the caller-resolved host recorded verbatim", resp)
	}
	if resp.InboxDir == "" {
		t.Fatal("resp dropped the inbox dir its callers render")
	}
	if _, err := os.Stat(resp.InboxDir); err != nil {
		t.Fatalf("the inbox must exist before the registration is visible: %v", err)
	}

	// A second call finds the existing row.
	again, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{Vendor: &vendor, Host: "box-1"}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !again.ExistingFound {
		t.Fatalf("resp = %+v, want the pre-write existence fact", again)
	}
}

// An explicit empty host stays empty: the hostname substitution is the CALLER's
// (D1a), so the op must never fill one in.
func TestRegisterNeverSubstitutesAHostname(t *testing.T) {
	cfg := newPool(t)
	vendor := "anthropic"
	resp, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{Vendor: &vendor, Host: ""}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if resp.ResolvedHost != "" || resp.Reg.Host != "" {
		t.Fatalf("resp = %+v, want an explicit empty host preserved", resp)
	}
}

// Bio presence: nil keeps whatever is on disk, non-nil sets it, and an explicit
// empty clears it. Without the pointer every re-register would clobber a
// hand-set bio.
func TestRegisterBioPresenceSemantics(t *testing.T) {
	cfg := newPool(t)
	vendor := "anthropic"
	actor := Context{ActorID: "claude-code"}
	now := time.Now().UTC()

	bio := "the original bio"
	if _, err := Register(cfg, actor, RegisterReq{Vendor: &vendor, Bio: &bio}, now); err != nil {
		t.Fatal(err)
	}
	kept, err := Register(cfg, actor, RegisterReq{Vendor: &vendor}, now)
	if err != nil {
		t.Fatal(err)
	}
	// The body round-trips through the registration file, which is
	// newline-terminated on disk; the presence semantics are what matter here.
	if strings.TrimSpace(kept.Reg.Body) != "the original bio" {
		t.Fatalf("body = %q, want an absent bio to preserve the existing one", kept.Reg.Body)
	}
	empty := ""
	cleared, err := Register(cfg, actor, RegisterReq{Vendor: &vendor, Bio: &empty}, now)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Reg.Body != "" {
		t.Fatalf("body = %q, want an explicit empty bio to clear it", cleared.Reg.Body)
	}
}

// A vendor nobody can name is still the shipped refusal, byte for byte — but
// only once BOTH hub-side fallbacks have failed. "sonnet" is the live roster's
// own example of an id the canonical table cannot name, with no row to read.
func TestRegisterRefusesAVendorNothingCanResolve(t *testing.T) {
	cfg := newPool(t)
	for _, req := range []RegisterReq{{}, {Vendor: ptr("")}, {Vendor: ptr("   ")}} {
		_, err := Register(cfg, Context{ActorID: "sonnet"}, req, time.Now().UTC())
		if err == nil || !strings.HasPrefix(err.Error(), "missing --vendor (recommended values:") {
			t.Fatalf("err = %v, want the shipped missing-vendor refusal", err)
		}
	}
}

// PRESENCE, not emptiness: an explicit `--vendor ""` is a REFUSAL even on a
// canonical id whose name would otherwise imply one. Testing emptiness instead
// would silently turn a caller's explicit clear into a guess (codex, PR #148
// gate).
func TestRegisterRefusesAnExplicitEmptyVendorEvenOnACanonicalID(t *testing.T) {
	for _, explicit := range []string{"", "   "} {
		cfg := newPool(t)
		_, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{Vendor: &explicit}, time.Now().UTC())
		if err == nil {
			t.Fatalf("explicit --vendor %q was silently resolved instead of refused", explicit)
		}
		if !strings.HasPrefix(err.Error(), "missing --vendor (recommended values:") {
			t.Fatalf("err = %v, want the shipped missing-vendor refusal", err)
		}
		// And nothing was written: the refusal precedes the registration.
		if _, serr := loop.ReadRegistration(cfg.AgentRegistrationPath("claude-code")); serr == nil {
			t.Fatal("a refused register still wrote a row")
		}
	}
	// The same id with NO vendor field at all (nil) does resolve — that is the
	// branch this one must not be confused with.
	cfg := newPool(t)
	resp, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{}, time.Now().UTC())
	if err != nil || resp.Reg.Vendor != "anthropic" {
		t.Fatalf("nil vendor: resp = %+v, err = %v, want hub resolution to anthropic", resp, err)
	}
}

// D1b: a nil Vendor is HUB-resolved — the actor's existing row first, then the
// canonical-id table. This is not deferrable to the client, because on a remote
// lane the client's own view is the mail-free shadow: a custom id like the
// roster's "sonnet" would never resolve there and every step-0 self-repair
// would fail (codex, PR #148 gate).
//
// The equivalence that matters: nil must behave exactly as the CLI's
// resolveAgentVendor would, which is why both fallbacks live behind one
// implementation (ResolveVendor) rather than being duplicated per layer.
func TestRegisterResolvesANilVendorHubSide(t *testing.T) {
	t.Run("existing row wins", func(t *testing.T) {
		cfg := newPool(t)
		// A custom id the canonical table cannot name, already enrolled.
		custom := "sonnet"
		explicit := "anthropic"
		if _, err := Register(cfg, Context{ActorID: custom}, RegisterReq{Vendor: &explicit}, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		// The bare re-register a turn-start self-check performs: no --vendor.
		resp, err := Register(cfg, Context{ActorID: custom}, RegisterReq{}, time.Now().UTC())
		if err != nil {
			t.Fatalf("a nil vendor against an existing custom-id row must succeed: %v", err)
		}
		if resp.Reg.Vendor != "anthropic" {
			t.Fatalf("vendor = %q, want the existing row's", resp.Reg.Vendor)
		}
	})

	t.Run("canonical id fallback", func(t *testing.T) {
		cfg := newPool(t)
		// No row at all; the id itself names the vendor.
		resp, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{}, time.Now().UTC())
		if err != nil {
			t.Fatalf("a nil vendor on a canonical id must resolve: %v", err)
		}
		if resp.Reg.Vendor != "anthropic" {
			t.Fatalf("vendor = %q, want anthropic from the canonical table", resp.Reg.Vendor)
		}
		// A `<canon>-suffix` variant resolves the same way.
		suffixed, err := Register(cfg, Context{ActorID: "codex-2"}, RegisterReq{}, time.Now().UTC())
		if err != nil {
			t.Fatalf("a suffixed canonical id must resolve: %v", err)
		}
		if suffixed.Reg.Vendor != "openai" {
			t.Fatalf("vendor = %q, want openai", suffixed.Reg.Vendor)
		}
	})

	t.Run("explicit always wins", func(t *testing.T) {
		cfg := newPool(t)
		override := "local"
		resp, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{Vendor: &override}, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if resp.Reg.Vendor != "local" {
			t.Fatalf("vendor = %q, want the explicit value over the canonical table", resp.Reg.Vendor)
		}
	})
}

// ResolveVendor is the seam both the hub and the CLI's resolveAgentVendor use,
// so its precedence is pinned directly too.
func TestResolveVendorPrecedence(t *testing.T) {
	cfg := newPool(t)
	if got := ResolveVendor(cfg, "sonnet"); got != "" {
		t.Fatalf("ResolveVendor(unknown) = %q, want empty", got)
	}
	if got := ResolveVendor(cfg, "claude-code"); got != "anthropic" {
		t.Fatalf("ResolveVendor(canonical) = %q, want anthropic", got)
	}
	explicit := "human"
	if _, err := Register(cfg, Context{ActorID: "sonnet"}, RegisterReq{Vendor: &explicit}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if got := ResolveVendor(cfg, "sonnet"); got != "human" {
		t.Fatalf("ResolveVendor(existing row) = %q, want human", got)
	}
	// A nil config is the no-pool case: the canonical table alone answers.
	if got := ResolveVendor(nil, "grok"); got != "xai" {
		t.Fatalf("ResolveVendor(nil cfg) = %q, want xai", got)
	}
}

// A FRESH serve claim owned by another process refuses the registration; the
// lane's own token is what lets its one-shot ops through.
func TestRegisterRefusesWhenLiveElsewhereUnlessTheTokenMatches(t *testing.T) {
	cfg := newPool(t)
	vendor := "anthropic"
	actor := Context{ActorID: "claude-code"}
	if _, err := Register(cfg, actor, RegisterReq{Vendor: &vendor}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	lease, err := loop.AcquireServeLease(cfg, "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = loop.ReleaseLease(lease) }()

	if _, err := Register(cfg, actor, RegisterReq{Vendor: &vendor}, time.Now().UTC()); err == nil {
		t.Fatal("a tokenless register must be refused while a fresh claim owns the id")
	} else if !strings.Contains(err.Error(), "is live elsewhere") {
		t.Fatalf("err = %v, want the live-elsewhere refusal", err)
	}
	if _, err := Register(cfg, actor, RegisterReq{Vendor: &vendor, ServeToken: lease.Token}, time.Now().UTC()); err != nil {
		t.Fatalf("the lane's own token must be accepted: %v", err)
	}
}

func TestRegisterRequiresCurrentServeTokenBeforePublication(t *testing.T) {
	cfg := newPool(t)
	vendor := "test"
	lease, err := loop.AcquireServeLease(cfg, "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if err := loop.ReleaseLease(lease); err != nil {
		t.Fatal(err)
	}
	req := RegisterReq{Vendor: &vendor, ServeToken: lease.Token}
	_, err = RegisterWithPrecommitValidation(cfg, Context{ActorID: "reviewer"}, req, time.Now(), func(RegisterResp) error {
		return errors.New("registration reached publication after release")
	})
	if !errors.Is(err, loop.ErrFenced) {
		t.Fatalf("register after release = %v, want ErrFenced", err)
	}
	if _, err := os.Stat(cfg.AgentRegistrationPath("reviewer")); !os.IsNotExist(err) {
		t.Fatalf("unexpected registration after release: %v", err)
	}
}

// Sweep is boot's discriminator, and its ORDER matters (C11): register self
// first, then sweep peers, so the caller's own row is never the one swept.
func TestRegisterSweepsOnlyWhenAskedAndOnlyAfterTheWrite(t *testing.T) {
	for _, sweep := range []bool{false, true} {
		cfg := newPool(t)
		vendor := "anthropic"
		// A long-dead peer with no claim: exactly what a sweep removes.
		if _, err := Register(cfg, Context{ActorID: "dead-peer"}, RegisterReq{Vendor: &vendor}, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		backdate(t, cfg, "dead-peer", time.Now().UTC().Add(-100*24*time.Hour))

		resp, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{Vendor: &vendor, Sweep: sweep}, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.Warnings) != 0 {
			t.Fatalf("warnings = %v, want none on a clean sweep", resp.Warnings)
		}
		_, statErr := os.Stat(cfg.AgentRegistrationPath("dead-peer"))
		if sweep && !os.IsNotExist(statErr) {
			t.Fatalf("Sweep:true left the dead row: %v", statErr)
		}
		if !sweep && statErr != nil {
			t.Fatalf("Sweep:false swept anyway: %v", statErr)
		}
		// The caller's own row survives its own sweep, fresh.
		if _, err := loop.ReadRegistration(cfg.AgentRegistrationPath("claude-code")); err != nil {
			t.Fatalf("the registrant's own row must survive its sweep: %v", err)
		}
	}
}

// Announce is a VIEW, not a count: the CLI prints three separate facts from it,
// and a remote lane's fan-out runs hub-side where it cannot recompute them.
func TestRegisterAnnounceReportsSentTotalAndPerPeerWarnings(t *testing.T) {
	cfg := newPool(t)
	vendor := "anthropic"
	enroll(t, cfg, "reachable-peer")
	enroll(t, cfg, "dead-peer")
	// A stale peer is skipped with a warning, exactly like any other per-peer
	// failure.
	backdate(t, cfg, "dead-peer", time.Now().UTC().Add(-100*24*time.Hour))

	resp, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{Vendor: &vendor, Announce: true}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if resp.Announce == nil {
		t.Fatal("Announce:true produced no view")
	}
	if resp.Announce.Total != 2 || resp.Announce.Sent != 1 {
		t.Fatalf("announce = %+v, want 1 of 2 peers reached", resp.Announce)
	}
	if len(resp.Announce.Warnings) != 1 {
		t.Fatalf("announce warnings = %v, want the undeliverable peer reported", resp.Announce.Warnings)
	}
	// The reachable peer really did get an inbox message.
	if n := countFiles(t, cfg.AgentInboxDir("reachable-peer")); n != 1 {
		t.Fatalf("peer inbox = %d files, want the announcement", n)
	}
	// Without the flag there is no view and no fan-out at all.
	quiet, err := Register(cfg, Context{ActorID: "claude-code"}, RegisterReq{Vendor: &vendor}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if quiet.Announce != nil {
		t.Fatalf("announce = %+v, want nil without the flag", quiet.Announce)
	}
}

// The response's registration view must round-trip every field: `boot` and
// `self-check` render from it, and a lossy view would silently blank a row.
func TestRegistrationViewRoundTripsEveryField(t *testing.T) {
	reg := &loop.Registration{
		AcceptAway:      true,
		AgentID:         "claude-code",
		ProtocolVersion: loop.CurrentProtocolVersion,
		Vendor:          "anthropic",
		ControlRepo:     "/repo",
		WorkingRepos:    []string{"/repo", "/other"},
		Host:            "box-1",
		LastSeen:        time.Now().UTC().Truncate(time.Second),
		Body:            "a bio",
	}
	got := RegistrationViewOf(reg).Registration()
	if got.AcceptAway != reg.AcceptAway || got.AgentID != reg.AgentID || got.ProtocolVersion != reg.ProtocolVersion || got.Vendor != reg.Vendor ||
		got.ControlRepo != reg.ControlRepo || got.Host != reg.Host || !got.LastSeen.Equal(reg.LastSeen) ||
		got.Body != reg.Body || strings.Join(got.WorkingRepos, ",") != strings.Join(reg.WorkingRepos, ",") {
		t.Fatalf("round trip = %+v, want %+v", got, reg)
	}
}

func TestRegisterRejectsAnInvalidAgentID(t *testing.T) {
	cfg := newPool(t)
	vendor := "anthropic"
	_, err := Register(cfg, Context{ActorID: "Not Valid"}, RegisterReq{Vendor: &vendor}, time.Now().UTC())
	if err == nil {
		t.Fatal("an invalid agent id must be refused before anything is written")
	}
	if errors.Is(err, ErrNotRegistered) {
		t.Fatalf("err = %v, want the id-validation error", err)
	}
}

func ptr(s string) *string { return &s }
