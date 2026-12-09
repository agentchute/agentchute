package cli

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

func TestHeldOnlyWakeSurvivesInjectionRecheck(t *testing.T) {
	cfg, rt := newRetirementRuntime(t)
	const id = "runner-test"
	mustWriteTestInbox(t, cfg.AgentClaimedDir(id), "peer", 2, []byte("held B"))
	// A's completion can arrive late after B replaced it. Both counts are one.
	if err := loop.SaveReceiveCompletion(cfg, id, rt.lease.Token, loop.ReceiveSetOf([]string{"A"})); err != nil {
		t.Fatal(err)
	}
	rt.opts.IdleGrace = 10 * time.Millisecond
	goIdle(rt)
	pr := attachPTYPipe(t, rt)
	startInjectLoop(t, rt)
	rt.pollOnce()
	waitUntil(t, 2*time.Second, func() bool {
		state, err := loop.LoadRunnerState(cfg, id)
		return err == nil && !state.LastInjection.IsZero()
	}, "held mail was never cued")
	if got := readPTYAfterClose(t, rt, pr); !strings.Contains(got, defaultRunnerPrompt) {
		t.Fatalf("cue: %q", got)
	}
	t.Setenv("AGENTCHUTE_SERVE_TOKEN", rt.lease.Token)
	if err := checkTo([]string{"--as", id, "--control-repo", cfg.ControlRepo}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if rt.hasPendingInboxMail() {
		t.Fatal("same session completed output for B")
	}
	// A reconnect needs to run the same final check against the hub's last
	// observed identities and the fresh local receipt.
	cfg.Remote = &loop.RemoteConfig{}
	if rt.hasPendingInboxMail() {
		t.Fatal("remote cue ignored fresh completion")
	}
	if err := loop.SaveReceiveCompletion(cfg, id, "previous session", *rt.lastTickHeld); err != nil {
		t.Fatal(err)
	}
	if !rt.hasPendingInboxMail() {
		t.Fatal("a restarted session failed to cue held mail")
	}
	rt.lastTickHeld = nil
	if rt.hasPendingInboxMail() {
		t.Fatal("missing old-hub tick data manufactured a wake")
	}
}

// m4_inject_recheck_test.go — M4 (deep-analysis-v2 addendum): the runner's
// injectLoop enqueues a wake as soon as pollOnce sees unseen inbox mail, but
// previously fired injectPrompt unconditionally once the injection window
// opened — with NO re-check that the mail was still there. In the claim
// race, the agent's own `check` (triggered by an earlier cue in the same
// batch) can claim the mail (moving it inbox -> .claimed) before this later
// cue actually injects, producing a spurious "check inbox" prompt into an
// already-empty inbox. Fix: injectIfPending re-lists the inbox immediately
// before injectPrompt and skips injection if nothing is pending.

// TestInjectIfPendingSkipsWhenInboxAlreadyClaimed is the load-bearing race
// test: mail that was claimed (moved out of the raw inbox) before injection
// fires must NOT produce an injection attempt.
func TestInjectIfPendingSkipsWhenReceiveOutputCompleted(t *testing.T) {
	root := setupShortRunFixture(t)
	cfg, err := loop.Discover(loop.DiscoverOpts{Cwd: root})
	if err != nil {
		t.Fatal(err)
	}
	rt := newPollTestRuntime(t, cfg, "runner-test")
	rt.diag = newRunnerDiagnostics(cfg, "runner-test")
	defer rt.diag.close()

	inbox := cfg.AgentInboxDir("runner-test")
	mustWriteTestInbox(t, inbox, "peer", 1, []byte("---\nfrom: peer\nto: runner-test\n---\n\nhi\n"))
	msgs, _, err := loop.ListInboxMessagesWithSkipped(inbox)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 {
		t.Fatalf("seed: got %d inbox messages, want 1", len(msgs))
	}
	// A successful check from the earlier cue completes output before
	// this queued wake gets its final chance to inject.
	t.Setenv("AGENTCHUTE_SERVE_TOKEN", rt.lease.Token)
	if err := checkTo([]string{"--as", "runner-test", "--control-repo", root}, io.Discard); err != nil {
		t.Fatal(err)
	}

	rt.injectIfPending(receiveQueuedWake(t, rt, false))

	log := readRunnerLog(t, cfg, "runner-test")
	if strings.Contains(log, "agentchute serve: inject prompt:") {
		t.Fatalf("injectIfPending attempted an injection into an already-claimed (empty) inbox; log:\n%s", log)
	}
}

// TestInjectIfPendingStillInjectsWhenMailPending is the non-regression half:
// a wake with mail genuinely still sitting in the inbox must still inject.
func TestInjectIfPendingStillInjectsWhenMailPending(t *testing.T) {
	root := setupShortRunFixture(t)
	cfg, err := loop.Discover(loop.DiscoverOpts{Cwd: root})
	if err != nil {
		t.Fatal(err)
	}
	rt := newPollTestRuntime(t, cfg, "runner-test")
	rt.diag = newRunnerDiagnostics(cfg, "runner-test")
	defer rt.diag.close()

	inbox := cfg.AgentInboxDir("runner-test")
	mustWriteTestInbox(t, inbox, "peer", 1, []byte("---\nfrom: peer\nto: runner-test\n---\n\nhi\n"))
	// Mail is genuinely still pending (never claimed).

	rt.injectIfPending(receiveQueuedWake(t, rt, false))

	log := readRunnerLog(t, cfg, "runner-test")
	if !strings.Contains(log, "agentchute serve: inject prompt:") {
		t.Fatalf("injectIfPending did not attempt an injection with mail still pending; log:\n%s", log)
	}
}

// TestInjectIfPendingStillInjectsOnMalformedFile mirrors the poll-side rule
// (TestRunnerPoll_WakesOnMalformedFile): a skipped/malformed file still
// counts as pending — the agent needs to run `check` to see it quarantined
// and get the corrective notice, so the cue must not be suppressed.
func TestInjectIfPendingStillInjectsOnMalformedFile(t *testing.T) {
	root := setupShortRunFixture(t)
	cfg, err := loop.Discover(loop.DiscoverOpts{Cwd: root})
	if err != nil {
		t.Fatal(err)
	}
	rt := newPollTestRuntime(t, cfg, "runner-test")
	rt.diag = newRunnerDiagnostics(cfg, "runner-test")
	defer rt.diag.close()

	inbox := cfg.AgentInboxDir("runner-test")
	mustWrite(t, filepath.Join(inbox, "not-a-seq-name.md"), []byte("body"))

	rt.injectIfPending(receiveQueuedWake(t, rt, false))

	log := readRunnerLog(t, cfg, "runner-test")
	if !strings.Contains(log, "agentchute serve: inject prompt:") {
		t.Fatalf("injectIfPending did not attempt an injection with a pending malformed file; log:\n%s", log)
	}
}
