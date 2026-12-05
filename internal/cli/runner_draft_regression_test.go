package cli

import (
	"bytes"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// A key press that begins like a terminal string
// (Alt+], Alt+Shift+P, Alt+Shift+X, Alt+_, Alt+^ on a terminal path without
// the kitty keyboard protocol, e.g. inside tmux) must stop looking like a terminal
// reply once its short recognition window expires.
func TestR5AltStringIntroducerHidesLaterTyping(t *testing.T) {
	for _, tc := range []struct{ intro, reply string }{
		{"\x1b]", "\x1b]11;rgb:0000/0000/0000\x07"},
		{"\x1bP", "\x1bP>|ghostty 1.4.0\x1b\\"},
		{"\x1bX", "\x1b_Gi=1;OK\x1b\\"},
		{"\x1b_", "\x1b_Gi=1;OK\x1b\\"},
		{"\x1b^", "\x1bP1+r\x1b\\"},
	} {
		var d runnerInput
		now := time.Now()
		d.observe([]byte(tc.intro), now) // one key press arrives as one read
		for i, b := range []byte("draft text") {
			d.observe([]byte{b}, now.Add(time.Duration(200+100*i)*time.Millisecond))
		}
		d.observe([]byte(tc.reply), now.Add(3*time.Second))
		if d.pausedSince().IsZero() {
			t.Errorf("%q, typing, then reply %q: draft in the line with the flag clear", tc.intro, tc.reply)
		}
	}
}

// Same state, other direction: until a BEL/ST arrives, a submitted prompt
// cannot release the flag, because neither the typing nor the Enter is seen.
func TestR5AltStringIntroducerThenSubmitReleases(t *testing.T) {
	r, root := draftRuntime(t)
	if err := r.forwardInput([]byte("\x1bP")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * loneEscapeDelay)
	for _, part := range []string{"hello", "\r"} {
		if err := r.forwardInput([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	runSubmitHook(t, root, "claude")
	r.refreshPromptSubmission()
	if r.inputSince.Load() != 0 {
		t.Fatal("Alt+Shift+P, typed prompt, Enter and a matching note: flag still set, no path to release")
	}
}

// Check-and-write is atomic with human input: once a human byte is in the
// PTY, no automatic byte follows it.
func TestR5NoAutomaticByteAfterFirstHumanByte(t *testing.T) {
	for round := 0; round < 20; round++ {
		r, _ := draftRuntime(t)
		stop := make(chan struct{})
		var wg sync.WaitGroup
		for _, auto := range [][]byte{[]byte("C"), {0x03}} {
			wg.Add(1)
			go func(p []byte) {
				defer wg.Done()
				for {
					select {
					case <-stop:
						return
					default:
					}
					_ = r.writeAutomatic(p)
				}
			}(auto)
		}
		time.Sleep(time.Millisecond)
		for i := 0; i < 20; i++ {
			if err := r.forwardInput([]byte("x")); err != nil {
				t.Fatal(err)
			}
		}
		close(stop)
		wg.Wait()
		data, err := os.ReadFile(r.ptmx.Name())
		if err != nil {
			t.Fatal(err)
		}
		first := bytes.IndexByte(data, 'x')
		if first < 0 || bytes.IndexAny(data[first:], "C\x03") >= 0 {
			t.Fatalf("round %d: automatic byte after human input: %q", round, data)
		}
	}
}

// Release condition, byte level: plain Enter, note strictly newer than the
// last key, within 5 s, not in the future. Non-keys after the Enter do not
// matter; a key after it does.
func TestR5ReleaseWindowAndTrailingInput(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		note  time.Duration // after the last key
		want  bool
	}{
		{"plain Enter, 4.9s", "draft\r", 4900 * time.Millisecond, true},
		{"plain Enter, 5.1s", "draft\r", 5100 * time.Millisecond, false},
		{"note equal to last key", "draft\r", 0, false},
		{"note before last key", "draft\r", -time.Millisecond, false},
		{"kitty Enter", "draft\x1b[13u", time.Second, true},
		{"Enter then focus, theme, CPR, left click, wheel, Enter release", "draft\r\x1b[O\x1b[?997;2n\x1b[1;1R\x1b[<0;3;4M\x1b[<0;3;4m\x1b[<64;3;4M\x1b[13;1:3u", time.Second, true},
		{"Enter then right press", "draft\r\x1b[<2;3;4M", time.Second, false},
		{"Enter then middle press", "draft\r\x1b[<1;3;4M", time.Second, false},
		{"Enter then lone Esc", "draft\r\x1b", time.Second, false},
		{"Shift+Enter", "draft\x1b[13;2u", time.Second, false},
		{"Alt+Enter", "draft\x1b\r", time.Second, false},
		{"backslash Enter", "draft\\\r", time.Second, false},
		{"backslash, focus, Enter", "draft\\\x1b[I\r", time.Second, false},
		{"Enter inside paste", bracketedPasteStart + "draft\r" + bracketedPasteEnd, time.Second, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := draftRuntime(t)
			for _, b := range []byte(tc.input) {
				if err := r.forwardInput([]byte{b}); err != nil {
					t.Fatal(err)
				}
			}
			// Age the input so the note lies in the past, then let a lone
			// Escape settle as a key.
			r.ptmxMu.Lock()
			shift := -10 * time.Second
			r.input.lastKey = r.input.lastKey.Add(shift)
			if !r.input.since.IsZero() {
				r.input.since = r.input.since.Add(shift)
			}
			if !r.input.sequenceAt.IsZero() {
				r.input.sequenceAt = r.input.sequenceAt.Add(shift)
			}
			note := r.input.lastKey.Add(tc.note)
			r.ptmxMu.Unlock()
			if err := os.Chtimes(r.input.submitPath, note, note); err != nil {
				t.Fatal(err)
			}
			r.refreshPromptSubmission()
			if got := r.inputSince.Load() == 0; got != tc.want {
				t.Fatalf("released=%v, want %v", got, tc.want)
			}
		})
	}
}

// Terminal output not in the owner's list, split at every byte boundary.
func TestR5MoreTerminalReportsAreNotKeys(t *testing.T) {
	nonKeys := []string{
		"\x1b[4;1$y",                     // ANSI-mode DECRPM
		"\x1b[48;30;90;600;900t",         // in-band resize report
		"\x1b[?1;1;1R",                   // DECXCPR
		"\x1b[?62;4;22c",                 // DA1
		"\x1b]52;c;aGVsbG8=\x1b\\",       // OSC 52 reply
		"\x1bP1+r544e=787465726d\x1b\\",  // XTGETTCAP reply
		"\x1bP1$r0;1m\x1b\\",             // DECRQSS reply
		"\x1b[<34;3;4M", "\x1b[<33;3;4M", // right and middle drag motion
		"\x1b[<2;3;4m", "\x1b[<1;3;4m", // right and middle release
		"\x1b[<66;3;4M", "\x1b[<67;3;4M", // horizontal wheel
		"\x1b[M #$", "\x1b[M##$", "\x1b[M`#$", // X10 left press, release, wheel
		"\x1b[32;3;4M", "\x1b[35;3;4M", // urxvt left press, release
	}
	now := time.Now()
	for _, seq := range nonKeys {
		for split := 0; split <= len(seq); split++ {
			var d runnerInput
			d.observe([]byte(seq[:split]), now)
			d.observe([]byte(seq[split:]), now.Add(10*time.Millisecond))
			if !d.pausedSince().IsZero() {
				t.Fatalf("non-key %q split at %d set the flag", seq, split)
			}
		}
	}
}

// A retry after typing can use the next idle window without interrupting the new turn.
func TestR5OneCtrlCPerFirstCue(t *testing.T) {
	for _, policy := range []interruptPolicy{interruptAlways, interruptAfterGrace} {
		t.Run(string(policy), func(t *testing.T) {
			r, root := draftRuntime(t)
			r.opts.InterruptPolicy = policy
			r.opts.BusyGrace = time.Millisecond
			r.opts.IdleGrace = time.Second // the host stays busy long enough for either policy to escalate
			r.lastOutputUnixNano.Store(time.Now().UnixNano())
			mustWriteSeqInbox(t, r.cfg.AgentInboxDir("bob"), "alice", 1, []byte("---\nfrom: alice\nto: bob\n---\n\nmail\n"))
			r.pollOnce()
			stage := func() string {
				data, err := os.ReadFile(r.ptmx.Name())
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			waitFor := func(want string) {
				t.Helper()
				limit := time.Now().Add(4 * time.Second)
				for !strings.Contains(stage(), want) && time.Now().Before(limit) {
					time.Sleep(2 * time.Millisecond)
				}
				if !strings.Contains(stage(), want) {
					t.Fatalf("timed out waiting for %q in %q", want, stage())
				}
			}
			done := make(chan struct{})
			go func() { defer close(done); r.injectLoop() }()
			defer func() { r.stopLoops(); <-done }()
			waitFor("\x03")
			if err := r.forwardInput([]byte("x")); err != nil { // inside the 300 ms after Ctrl-C
				t.Fatal(err)
			}
			time.Sleep(400 * time.Millisecond)
			if err := r.forwardInput([]byte("\r")); err != nil {
				t.Fatal(err)
			}
			runSubmitHook(t, root, "claude")
			r.pollOnce()
			waitFor(defaultRunnerPrompt)
			want := "\x03x\r" + defaultRunnerPrompt + "\r"
			if got := stage(); got != want {
				t.Fatalf("wrapper received %q, want %q", got, want)
			}
		})
	}
}

func TestCodexForeignSubmitHookKeepsDraftPaused(t *testing.T) {
	r, root := draftRuntime(t)
	if err := r.forwardInput([]byte("draft\r")); err != nil {
		t.Fatal(err)
	}
	// Both hooks inherit the same token and lane identity. Only their cwd differs.
	for _, tc := range []struct {
		cwd    string
		paused bool
	}{{t.TempDir(), true}, {root, false}} {
		codexHookFeed(t, "UserPromptSubmit", tc.cwd)
		runSubmitHook(t, root, "codex")
		r.refreshPromptSubmission()
		if got := r.inputSince.Load() != 0; got != tc.paused {
			t.Fatalf("hook cwd %q: paused = %t, want %t", tc.cwd, got, tc.paused)
		}
	}
}
