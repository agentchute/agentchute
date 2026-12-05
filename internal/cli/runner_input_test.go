package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

func TestRunnerInputNonKeysAcrossReads(t *testing.T) {
	nonKeys := []string{
		"\x1b[I", "\x1b[O", "\x1b[23;41R", "\x1b[?1;2R", "\x1b[?1;2c", "\x1b[>0;276;0c", "\x1b[=1;2c",
		"\x1b[?2026;2$y", "\x1b[?3u", "\x1b[?997;1n", "\x1b[?997;2n", "\x1b[1;1R", "\x1b[1;2R", "\x1b[12345z", "\x1b[?9999A", "\x1b[>999u", "\x1b[8;30;90t", "\x1b[0n",
		"\x1b]11;rgb:ffff/0000/ffff\a", "\x1b]10;rgb:ff/ff/ff\x1b\\",
		"\x1bP>|terminal\x1b\\", "\x1b_Gi=31;OK\x1b\\",
		"\x1b[<0;10;9M", "\x1b[<4;10;9M", "\x1b[<32;10;9M", "\x1b[<35;10;9M", "\x1b[<64;4;6M", "\x1b[<2;4;6m", "\x1b[M\x60!!",
		"\x1b[96;1;1M", "\x1b[M#!!", "\x1b[13;1:3u", "\x1b[97;2:3;65u", "\x1b[1;2:3A",
		bracketedPasteStart + bracketedPasteEnd,
	}
	now := time.Now()
	for _, seq := range nonKeys {
		for split := 0; split <= len(seq); split++ {
			var d runnerInput
			d.observe([]byte(seq[:split]), now)
			d.observe([]byte(seq[split:]), now)
			if !d.pausedSince().IsZero() {
				t.Fatalf("non-key %q split at %d paused quiet session", seq, split)
			}
			d.observe([]byte("q\r"), now)
			for i := range []byte(seq) {
				d.observe([]byte{seq[i]}, now.Add(time.Second))
			}
			if !d.enter || !d.lastKey.Equal(now) || !d.sequenceAt.IsZero() {
				t.Fatalf("non-key %q changed pending Enter", seq)
			}
		}
	}
}

func TestRunnerDraftKeysAndNewlines(t *testing.T) {
	for _, tc := range []struct {
		keys     string
		eligible bool
	}{
		{"x", false}, {"\x03", false}, {"\x15", false}, {"\t", false}, {"\x1b[A", false},
		{"\x1b", false}, {"\x1bOP", false}, {"\x1b[1;2P", false}, {"\x1b[<2;4;6M", false}, {"\x1b[<1;4;6M", false}, {"\x1b[<18;4;6M", false},
		{"\x1b[M\"!!", false}, {"\x1b[34;4;6M", false}, {"\x1b[15~", false},
		{"x\r", true}, {"x\x1b[13u", true}, {"x\x1b[13;1:1u", true}, {"x\x1b[27;1;13~", true},
		{"x\\\r", false}, {"x\\\x1b[13;1u", false}, {"x\x1b\r", false}, {"x\n", false},
		{"x\x1b[13;2u", false}, {"x\x1b[13;3u", false}, {"x\x1b[27;2;13~", false},
		{bracketedPasteStart + "one\rtwo\r" + bracketedPasteEnd, false}, {"x\rnew draft", false},
	} {
		var d runnerInput
		for _, b := range []byte(tc.keys) {
			d.observe([]byte{b}, time.Now())
		}
		if d.pausedSince().IsZero() || d.enter != tc.eligible {
			t.Errorf("%q pause=%v eligible=%v", tc.keys, d.pausedSince(), d.enter)
		}
	}
}

func draftRuntime(t *testing.T) (*runnerRuntime, string) {
	t.Helper()
	root, cfg := setupConsumeFixture(t)
	r := newPollTestRuntime(t, cfg, "bob")
	r.opts.Guarded = true
	r.opts.WrapperArgs = []string{"claude"}
	var err error
	r.ptmx, err = os.CreateTemp(t.TempDir(), "wrapper-input")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.closePTY)
	r.startInputTracking()
	if _, err := os.Stat(r.input.submitPath); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_SERVE_TOKEN", r.channel.Token())
	t.Setenv("AGENTCHUTE_GUARD", "1")
	t.Setenv("AGENTCHUTE_AGENT_ID", "bob")
	t.Setenv("AGENTCHUTE_VENDOR", "openai")
	return r, root
}

func runSubmitHook(t *testing.T, root, host string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(orig); err != nil {
			t.Error(err)
		}
	}()
	_, err = captureStdout(t, func() error {
		if host == "muse" {
			return cmdSelfCheck([]string{"--muse-hook", "UserPromptSubmit", "--as", "bob", "--control-repo", root})
		}
		return cmdPending([]string{"--" + host + "-hook", "UserPromptSubmit", "--as", "bob", "--control-repo", root})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRunnerSubmitBelongsToLatestKeyAndSession(t *testing.T) {
	r, root := draftRuntime(t)
	for _, host := range []string{"codex", "claude", "muse"} {
		if err := r.forwardInput([]byte("draft\r")); err != nil {
			t.Fatal(err)
		}
		// A swallowed Enter has no hook, and an earlier note is stale.
		early := time.Now().Add(-time.Hour)
		if err := os.Chtimes(r.input.submitPath, early, early); err != nil {
			t.Fatal(err)
		}
		r.refreshPromptSubmission()
		if r.inputSince.Load() == 0 {
			t.Fatal("Enter alone released draft")
		}
		t.Setenv("AGENTCHUTE_SERVE_TOKEN", "previous-session")
		runSubmitHook(t, root, "claude")
		r.refreshPromptSubmission()
		if r.inputSince.Load() == 0 {
			t.Fatal("wrong session released draft")
		}
		t.Setenv("AGENTCHUTE_SERVE_TOKEN", r.channel.Token())
		if err := r.forwardInput([]byte("next")); err != nil {
			t.Fatal(err)
		}
		runSubmitHook(t, root, host)
		r.refreshPromptSubmission()
		if r.inputSince.Load() == 0 {
			t.Fatal("late hook released type-ahead")
		}
		if err := r.forwardInput([]byte("\r")); err != nil {
			t.Fatal(err)
		}
		runSubmitHook(t, root, host)
		r.refreshPromptSubmission()
		if r.inputSince.Load() != 0 {
			t.Fatalf("%s matching submission did not release", host)
		}
	}
}

func TestRunnerWakeWaitsThroughRecueAndInterrupt(t *testing.T) {
	old := recueInterval
	recueInterval = 20 * time.Millisecond
	defer func() { recueInterval = old }()
	for _, tc := range []struct {
		policy interruptPolicy
		repeat bool
	}{
		{interruptAfterIdle, false}, {interruptAfterIdle, true}, {interruptAfterGrace, false}, {interruptAlways, false},
	} {
		t.Run(string(tc.policy)+map[bool]string{true: "-repeat"}[tc.repeat], func(t *testing.T) {
			r, root := draftRuntime(t)
			r.opts.InterruptPolicy = tc.policy
			r.opts.BusyGrace = time.Millisecond
			r.opts.IdleGrace = 10 * time.Millisecond
			r.injectedThisPeriod = tc.repeat
			inbox := r.cfg.AgentInboxDir("bob")
			mustWriteSeqInbox(t, inbox, "alice", 1, []byte("---\nfrom: alice\nto: bob\n---\n\nmail\n"))
			if err := r.forwardInput([]byte("draft")); err != nil {
				t.Fatal(err)
			}
			r.pollOnce()
			stage := func() string {
				data, err := os.ReadFile(r.ptmx.Name())
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			done := make(chan struct{})
			go func() { defer close(done); r.injectLoop() }()
			defer func() { r.stopLoops(); <-done }()
			time.Sleep(235 * time.Millisecond)
			r.pollOnce()
			if got := stage(); got != "draft" {
				t.Fatalf("injected into draft: %q", got)
			}
			st, err := loop.LoadRunnerState(r.cfg, "bob")
			if err != nil || st.DraftSince == nil || !st.PendingWake {
				t.Fatalf("parked state %+v %v", st, err)
			}
			out, err := captureStdout(t, func() error { return cmdStatus([]string{"--control-repo", root, "--as", "bob"}) })
			if err != nil {
				t.Fatal(err)
			}
			for _, msg := range []string{out, checkInboxState(r.cfg, "bob").Message} {
				if !strings.Contains(msg, "no prompt-submitted note seen in this serve session") || !strings.Contains(msg, "for a prompt to be submitted") || !strings.Contains(msg, "agentchute check --as bob") {
					t.Fatal(msg)
				}
			}
			if err := r.forwardInput([]byte("\r")); err != nil {
				t.Fatal(err)
			}
			runSubmitHook(t, root, "claude")
			time.Sleep(12 * time.Millisecond) // the wrapper is idle by the next poll
			r.pollOnce()
			want := "draft\r" + defaultRunnerPrompt + "\r"
			limit := time.Now().Add(2 * time.Second)
			for stage() != want && time.Now().Before(limit) {
				time.Sleep(5 * time.Millisecond)
			}
			if got := stage(); got != want {
				t.Fatalf("unparked: got %q, want %q", got, want)
			}
			if r.inputSince.Load() != 0 {
				t.Fatal("runner cue armed its own pause")
			}
		})
	}
}

func TestRunnerDraftAtomicWrites(t *testing.T) {
	r, _ := draftRuntime(t)
	for i := 0; i < 100; i++ {
		r.input = runnerInput{submitPath: r.input.submitPath}
		r.publishInputPause()
		before, err := r.ptmx.Stat()
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		var cueErr, humanErr error
		wg.Add(2)
		go func() { defer wg.Done(); <-start; cueErr = r.writeAutomatic([]byte("cue\r")) }()
		go func() { defer wg.Done(); <-start; humanErr = r.forwardInput([]byte("x")) }()
		close(start)
		wg.Wait()
		if humanErr != nil {
			t.Fatal(humanErr)
		}
		data, err := os.ReadFile(r.ptmx.Name())
		if err != nil {
			t.Fatal(err)
		}
		got := string(data[before.Size():])
		if !(got == "x" && errors.Is(cueErr, errDraftActive)) && !(got == "cue\rx" && cueErr == nil) {
			t.Fatalf("output %q, cue error %v", got, cueErr)
		}
	}
}

func TestRunnerPrefillAndHookCoverage(t *testing.T) {
	r, _ := draftRuntime(t)
	for _, tc := range []struct {
		args                     []string
		guarded, tracked, paused bool
	}{
		{[]string{"claude", "--prefill", "hello"}, true, true, true},
		{[]string{"claude", "--prefill=hello"}, true, true, true},
		{[]string{"claude", "--prefill-b64=aGk", "--deep-link-origin"}, true, true, true},
		{[]string{"claude", "--prefill-b64=aGk"}, true, true, false},
		{[]string{"claude", "--", "--prefill", "positional"}, true, true, false},
		{[]string{"codex"}, true, true, false}, {[]string{"claude"}, true, true, false},
		{[]string{"claude"}, false, false, false}, {[]string{"codex"}, false, false, false},
		{[]string{"gemini"}, true, false, false}, {[]string{"muse"}, true, true, false},
		{[]string{"agy"}, true, false, false}, {[]string{"grok"}, false, false, false},
	} {
		r.input = runnerInput{}
		_ = os.Remove(promptSubmitPath(r.cfg, "bob", r.channel.Token()))
		r.opts.Guarded, r.opts.WrapperArgs = tc.guarded, tc.args
		r.startInputTracking()
		if (r.input.submitPath != "") != tc.tracked || (!r.input.pausedSince().IsZero()) != tc.paused {
			t.Fatalf("%v guarded=%v: %+v", tc.args, tc.guarded, r.input)
		}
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

func TestRunnerSubmissionWindowAndNoMailDiagnostics(t *testing.T) {
	r, root := draftRuntime(t)
	if err := r.forwardInput([]byte("draft\r")); err != nil {
		t.Fatal(err)
	}
	r.pollOnce()
	for _, out := range []string{checkInboxState(r.cfg, "bob").Message, mailboxDetails(r.cfg, "bob", nil, time.Now())} {
		if !strings.Contains(out, "no prompt-submitted note seen") || !strings.Contains(out, "for a prompt to be submitted") {
			t.Fatal(out)
		}
	}
	// Replay the observed timestamps without waiting five seconds in the test.
	now := time.Now()
	r.input.lastKey = now.Add(-submitWindow - time.Second)
	recordPromptSubmit(r.cfg, "bob", now)
	r.pollOnce()
	if r.inputSince.Load() == 0 {
		t.Fatal("late background hook released a swallowed Enter")
	}
	if out := checkInboxState(r.cfg, "bob").Message; strings.Contains(out, "no prompt-submitted note seen") || !strings.Contains(out, "for a prompt to be submitted") {
		t.Fatal(out)
	}
	if err := r.forwardInput([]byte("\r")); err != nil {
		t.Fatal(err)
	}
	runSubmitHook(t, root, "claude")
	r.pollOnce()
	if r.inputSince.Load() != 0 {
		t.Fatal("prompt inside the window did not release")
	}
}

func TestRunnerLoneEscape(t *testing.T) {
	var d runnerInput
	now := time.Now()
	d.observe([]byte{0x1b}, now)
	if !d.since.IsZero() || d.pausedSince().IsZero() {
		t.Fatal("ambiguous prefix must temporarily hold writes")
	}
	d.expireAmbiguousEscape(now.Add(loneEscapeDelay))
	if d.state != inputPlain || d.since.IsZero() || d.enter {
		t.Fatal("standalone Escape is a key")
	}
	d = runnerInput{}
	d.observe([]byte{0x1b}, now)
	d.observe([]byte("[?997;2n"), now.Add(loneEscapeDelay/2))
	if !d.pausedSince().IsZero() {
		t.Fatal("split theme report parked a quiet session")
	}
}
