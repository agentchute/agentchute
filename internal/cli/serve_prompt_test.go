package cli

import (
	"bytes"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

// serve_prompt_test.go — the runner must not type its cue (or its Ctrl-C) into
// a permission or choice question that is on screen. Before this, a quiet
// question looked idle, so the cue and its Enter went into the question
// (measured with a synthetic PTY: `[agentchute] check inbox\r` arrived 5 s
// after the send). The screens below are modelled on the hosts' dialogs; they
// are not captures.

const (
	// An Ink-style redraw: erase the old frame, then the dialog line by line.
	claudeQuestion = "\x1b[2K\x1b[1A\x1b[2K\x1b[G" +
		"\x1b[38;5;153m╭──────────────────────────────────────────╮\x1b[39m\r\n" +
		"\x1b[38;5;153m│\x1b[39m \x1b[1mBash command\x1b[22m\r\n" +
		"\x1b[38;5;153m│\x1b[39m   git push origin main\r\n" +
		"\x1b[38;5;153m│\x1b[39m Do you want to proceed?\r\n" +
		"\x1b[38;5;153m│\x1b[39m \x1b[38;5;153m❯ 1. Yes\x1b[39m\r\n" +
		"\x1b[38;5;153m│\x1b[39m   2. Yes, and don't ask again for git push commands\r\n" +
		"\x1b[38;5;153m│\x1b[39m   3. No, and tell Claude what to do differently \x1b[2m(esc)\x1b[22m\r\n" +
		"\x1b[38;5;153m╰──────────────────────────────────────────╯\x1b[39m\r\n"

	// A cell-addressed draw: rows are placed with cursor moves, never "\n".
	codexQuestion = "\x1b[18;1H\x1b[1mWould you like to run the following command?\x1b[0m" +
		"\x1b[20;3H$ git push origin main" +
		"\x1b[22;1H\x1b[36m›\x1b[0m\x1b[1C1. Yes, proceed (y)" +
		"\x1b[23;3H2. Yes, and don't ask again for this command (a)" +
		"\x1b[24;3H3. No, and tell Codex what to do differently (esc)" +
		"\x1b[26;3H\x1b[2mPress enter to confirm or esc to cancel\x1b[0m"

	geminiQuestion = "\x1b[2K\x1b[1A" +
		"Allow execution of: 'git'?\r\n\r\n" +
		"\x1b[32m● 1. Yes, allow once\x1b[39m\r\n" +
		"  2. Yes, allow always ...\r\n" +
		"  3. No, suggest changes (esc)\r\n"

	// The host's ordinary input box, under prose that offers numbered choices.
	claudeComposer = "\x1b[2m────────────────────────\x1b[22m\r\n" +
		"> \r\n" +
		"\x1b[2m────────────────────────\x1b[22m\r\n" +
		"  ? for shortcuts\r\n"
	claudeIdle = "⏺ Which do you prefer?\r\n" +
		"  1. Yes, apply both\r\n" +
		"  2. No, only the first\r\n\r\n" + claudeComposer
)

func TestQuestionAppearingAfterIdleBlocksAutomaticWrite(t *testing.T) {
	_, rt := newRetirementRuntime(t)
	captured := attachPTYPipe(t, rt)
	rt.noteOutput([]byte(claudeQuestion))
	for _, input := range [][]byte{promptInjectionBytes(rt.opts), {0x03}} {
		if err := rt.writeAutomatic(input); err == nil {
			t.Fatalf("unexpected automatic write of %q", input)
		}
	}
	if got := readPTYAfterClose(t, rt, captured); got != "" {
		t.Fatalf("wrote %q into the question", got)
	}
}

func TestVisibleQuestion(t *testing.T) {
	filler := strings.Repeat("compiling package after package\r\n", 12)
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"claude permission menu", claudeQuestion, true},
		{"codex approval, rows placed by cursor moves", codexQuestion, true},
		{"gemini permission menu", geminiQuestion, true},
		{"menu with the cursor moved to No", "Do you want to proceed?\r\n  1. Yes\r\n❯ 2. No\r\n", true},
		{"plain yes/no prompt", "Overwrite existing file? [y/N] ", true},
		{"yes/no prompt, long form", "Continue (yes/no)? ", true},
		{"picker with a confirm hint", "  Select model\r\n  ❯ opus\r\n    sonnet\r\n\r\n  Enter to confirm · Esc to exit\r\n", true},
		{"question below earlier output", filler + claudeQuestion, true},

		{"nothing printed", "", false},
		{"shell prompt", "$ ", false},
		{"input box under prose that lists Yes and No", claudeIdle, false},
		{"input box under prose that ends with (y/n)", "⏺ Should I go ahead? (y/n)\r\n\r\n" + claudeComposer, false},
		{"input box under a short numbered summary", "● 1. Fixed the parser\r\n  2. Ran the tests\r\n\r\n" + claudeComposer, false},
		{"input box under prose that names a key hint", "⏺ In that dialog press Esc to cancel.\r\n  Then run it again.\r\n  It should pass now.\r\n\r\n" + claudeComposer, false},
		{"codex input box", "\x1b[20;1H• Done. Tests pass.\x1b[22;1H› \x1b[24;3H? for shortcuts", false},
		{"quoted hint above a short input box", "Press Esc to cancel.\r\n› \r\n? for shortcuts", false},
		{"quoted confirmation above a shell prompt", "Press enter to confirm\r\n$ ", false},
		{"question scrolled away by later output", claudeQuestion + filler, false},
		{"question wiped by a screen clear", claudeQuestion + "\x1b[2J\x1b[H$ ", false},
		{"question left behind on the main screen", claudeQuestion + "\x1b[?1049h" + claudeComposer, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := visibleQuestion([]byte(tc.raw)); got != tc.want {
				t.Fatalf("visibleQuestion = %v, want %v\nscreen: %q", got, tc.want, tc.raw)
			}
		})
	}
}

func TestKeystroke(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"enter", "\r", true},
		{"a digit", "1", true},
		{"a letter", "y", true},
		{"bare escape", "\x1b", true},
		{"ctrl-c", "\x03", true},
		{"enhanced enter", "\x1b[13;1u", true},
		{"pasted text", "\x1b[200~no\x1b[201~", true},
		{"arrow then enter", "\x1b[B\r", true},

		{"empty", "", false},
		{"arrow down", "\x1b[B", false},
		{"arrow up, application mode", "\x1bOA", false},
		{"shift-tab", "\x1b[Z", false},
		{"focus lost", "\x1b[O", false},
		{"focus gained", "\x1b[I", false},
		{"cursor position report", "\x1b[24;80R", false},
		{"device attributes report", "\x1b[?62;22c", false},
		{"keyboard mode report", "\x1b[?1u", false},
		{"colour report", "\x1b]11;rgb:0000/0000/0000\x1b\\", false},
		{"mouse move", "\x1b[<35;10;5M", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := keystroke([]byte(tc.in)); got != tc.want {
				t.Fatalf("keystroke(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// ptyRecorder collects what the runner types, readable while the PTY is open.
type ptyRecorder struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (p *ptyRecorder) String() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.buf.String()
}

func recordPTY(t *testing.T, rt *runnerRuntime) *ptyRecorder {
	t.Helper()
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rt.ptmx = pw
	rec := &ptyRecorder{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		chunk := make([]byte, 4096)
		for {
			n, err := pr.Read(chunk)
			if n > 0 {
				rec.mu.Lock()
				rec.buf.Write(chunk[:n])
				rec.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		rt.closePTY()
		<-done
		_ = pr.Close()
	})
	return rec
}

func deliverTestMail(t *testing.T, cfg *loop.Config, n uint64) {
	t.Helper()
	mustWriteTestInbox(t, cfg.AgentInboxDir("runner-test"), "peer", n, []byte("---\nfrom: peer\nto: runner-test\n---\n\nhi\n"))
}

// The measured case: a question is on screen, nothing moves, mail arrives.
// Nothing may be typed, and the wake must stay owed: when a person answers and
// the host returns to its input box, the cue arrives once.
func TestCueWaitsForQuietQuestionThenArrives(t *testing.T) {
	cfg, rt := newRetirementRuntime(t)
	rec := recordPTY(t, rt)
	startInjectLoop(t, rt)

	rt.noteOutput([]byte(claudeQuestion))
	deliverTestMail(t, cfg, 1)
	rt.pollOnce()
	a := rt.outstandingWake()
	if a == nil {
		t.Fatal("no wake queued for new mail")
	}
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(readRunnerLog(t, cfg, "runner-test"), "waits: a question is on screen")
	}, "the runner did not report that it is holding the cue")
	// Several more polls and several waiter rounds: still silent, still owed.
	for i := 0; i < 3; i++ {
		rt.pollOnce()
		time.Sleep(250 * time.Millisecond)
	}
	if got := rec.String(); got != "" {
		t.Fatalf("runner typed %q into a visible question", got)
	}
	if got := rt.outstandingWake(); got != a {
		t.Fatalf("the held wake changed while waiting: got %+v, want %+v", got, a)
	}
	st, err := loop.LoadRunnerState(cfg, "runner-test")
	if err != nil {
		t.Fatal(err)
	}
	if !st.PendingWake || !st.LastInjection.IsZero() {
		t.Fatalf("runner.json while holding: pending_wake=%v last_injection=%v, want an owed wake and no injection", st.PendingWake, st.LastInjection)
	}
	if n := strings.Count(readRunnerLog(t, cfg, "runner-test"), "waits: a question is on screen"); n != 1 {
		t.Fatalf("holding was logged %d times, want once per wake", n)
	}

	// A person answers; the host redraws its ordinary input box.
	rt.noteInput([]byte("1"))
	rt.noteOutput([]byte(claudeComposer))
	want := rt.opts.Prompt + "\r"
	waitUntil(t, 3*time.Second, func() bool { return rec.String() == want }, "the cue did not arrive after the question was answered")
	waitUntil(t, 2*time.Second, func() bool { return rt.outstandingWake() == nil }, "the delivered wake stayed outstanding")
	time.Sleep(300 * time.Millisecond)
	if got := rec.String(); got != want {
		t.Fatalf("runner typed %q, want exactly one cue %q", got, want)
	}
	msgs, err := loop.ListInboxMessages(cfg.AgentInboxDir("runner-test"))
	if err != nil || len(msgs) != 1 {
		t.Fatalf("inbox after the wait: %d message(s), err %v; want the one message still there", len(msgs), err)
	}
}

// Ordinary screens keep their wake, including prose that reads like a question.
func TestCueStillTypedAtOrdinaryPrompts(t *testing.T) {
	for name, screen := range map[string]string{
		"nothing printed":             "",
		"shell prompt":                "$ ",
		"input box under yes/no text": claudeIdle,
	} {
		t.Run(name, func(t *testing.T) {
			cfg, rt := newRetirementRuntime(t)
			rec := recordPTY(t, rt)
			startInjectLoop(t, rt)
			if screen != "" {
				rt.noteOutput([]byte(screen))
			}
			deliverTestMail(t, cfg, 1)
			rt.pollOnce()
			want := rt.opts.Prompt + "\r"
			waitUntil(t, 2*time.Second, func() bool { return rec.String() == want }, "the cue was not typed at an ordinary prompt")
		})
	}
}

// Keys that only move within a question, and reports the terminal sends on its
// own (focus lost, cursor position), do not answer it.
func TestQuestionOutlivesNavigationAndTerminalReports(t *testing.T) {
	cfg, rt := newRetirementRuntime(t)
	rec := recordPTY(t, rt)
	startInjectLoop(t, rt)

	rt.noteOutput([]byte(codexQuestion))
	deliverTestMail(t, cfg, 1)
	rt.pollOnce()
	for _, in := range []string{"\x1b[B", "\x1b[O", "\x1b[24;80R", "\x1b[A"} {
		rt.noteInput([]byte(in))
	}
	time.Sleep(700 * time.Millisecond)
	if got := rec.String(); got != "" {
		t.Fatalf("runner typed %q after navigation keys and terminal reports", got)
	}
	// Enter answers it. No redraw is needed for the cue to be released.
	rt.noteInput([]byte("\r"))
	waitUntil(t, 3*time.Second, func() bool { return strings.Contains(rec.String(), rt.opts.Prompt) }, "the cue did not arrive after Enter")
}

// Old question text must not hold a wake for ever: once later output has
// pushed it away, the cue goes out with no key pressed.
func TestQuestionScrolledAwayReleasesCue(t *testing.T) {
	cfg, rt := newRetirementRuntime(t)
	rec := recordPTY(t, rt)
	startInjectLoop(t, rt)

	rt.noteOutput([]byte(claudeQuestion))
	deliverTestMail(t, cfg, 1)
	rt.pollOnce()
	time.Sleep(500 * time.Millisecond)
	if got := rec.String(); got != "" {
		t.Fatalf("runner typed %q into a visible question", got)
	}
	rt.noteOutput([]byte(strings.Repeat("running step\r\n", 10) + claudeComposer))
	waitUntil(t, 3*time.Second, func() bool { return strings.Contains(rec.String(), rt.opts.Prompt) }, "stale question text kept holding the cue")
}

// The question arrives a byte or a few at a time, splitting colour sequences
// and multi-byte characters across reads.
func TestQuestionSeenAcrossFragmentedOutput(t *testing.T) {
	for name, screen := range map[string]string{"claude": claudeQuestion, "codex": codexQuestion, "gemini": geminiQuestion} {
		t.Run(name, func(t *testing.T) {
			_, rt := newRetirementRuntime(t)
			raw := []byte(screen)
			for i, step := 0, 0; i < len(raw); step++ {
				n := []int{1, 2, 3, 5, 7}[step%5]
				if i+n > len(raw) {
					n = len(raw) - i
				}
				rt.noteOutput(raw[i : i+n])
				i += n
			}
			if !rt.questionVisible() {
				t.Fatal("a question delivered in fragments was not recognised")
			}
		})
	}
}

// The runner keeps a bounded tail and does no allocation per output chunk.
func TestScreenTailIsBoundedAndCheap(t *testing.T) {
	_, rt := newRetirementRuntime(t)
	line := []byte("\x1b[32mcompiling package after package\x1b[39m\r\n")
	rt.noteOutput([]byte(claudeQuestion))
	for i := 0; i < 4*screenTailBytes/len(line); i++ {
		rt.noteOutput(line)
	}
	if rt.questionVisible() {
		t.Fatal("a question far above the kept tail still counts as visible")
	}
	if got := len(rt.screen.snapshot()); got > screenTailBytes {
		t.Fatalf("kept %d bytes of output, want at most %d", got, screenTailBytes)
	}
	// One chunk larger than the whole tail, ending in a question.
	rt.noteOutput(append(bytes.Repeat(line, 2*screenTailBytes/len(line)), claudeQuestion...))
	if !rt.questionVisible() {
		t.Fatal("a question at the end of one large chunk was not recognised")
	}
	if allocs := testing.AllocsPerRun(200, func() { rt.noteOutput(line) }); allocs != 0 {
		t.Fatalf("noteOutput allocates %.1f times per chunk, want 0", allocs)
	}
}

// --interrupt-policy always: the runner must not send Ctrl-C into a question
// either. Once it is answered, the configured interrupt happens as before.
func TestInterruptHeldWhileQuestionVisible(t *testing.T) {
	_, rt := newRetirementRuntime(t)
	rt.opts.InterruptPolicy = interruptAlways
	neverIdle(rt)
	rec := recordPTY(t, rt)
	rt.noteOutput([]byte(claudeQuestion))

	a := receiveQueuedWake(t, rt, false)
	done := make(chan bool, 1)
	go func() { done <- rt.waitForInjectionWindow(a) }()
	select {
	case <-done:
		t.Fatal("the wait ended while a question was on screen")
	case <-time.After(600 * time.Millisecond):
	}
	if got := rec.String(); got != "" {
		t.Fatalf("runner typed %q into a visible question under the always policy", got)
	}
	rt.noteInput([]byte("\r"))
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("the wait gave up after the question was answered")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the wait did not resume after the question was answered")
	}
	if got := rec.String(); got != "\x03" {
		t.Fatalf("after the answer the runner typed %q, want the one configured Ctrl-C", got)
	}
}

// --interrupt-policy after-grace: time spent holding for a question is not
// busy time. A wrapper that starts work on the answer gets the whole grace
// before the Ctrl-C, not an interrupt the moment the question is gone.
func TestBusyGraceRestartsAfterQuestion(t *testing.T) {
	_, rt := newRetirementRuntime(t)
	rt.opts.InterruptPolicy = interruptAfterGrace
	rt.opts.BusyGrace = time.Second
	neverIdle(rt)
	rec := recordPTY(t, rt)
	rt.noteOutput([]byte(claudeQuestion))

	a := receiveQueuedWake(t, rt, false)
	done := make(chan bool, 1)
	go func() { done <- rt.waitForInjectionWindow(a) }()
	time.Sleep(1300 * time.Millisecond) // longer than the grace, all of it holding
	if got := rec.String(); got != "" {
		t.Fatalf("runner typed %q into a visible question", got)
	}
	rt.noteInput([]byte("1"))
	time.Sleep(450 * time.Millisecond)
	if got := rec.String(); got != "" {
		t.Fatalf("runner typed %q right after the answer; the busy grace did not start again", got)
	}
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("the wait gave up after the question was answered")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("the configured interrupt never came after the new grace")
	}
	if got := rec.String(); got != "\x03" {
		t.Fatalf("runner typed %q, want the one configured Ctrl-C", got)
	}
}

// A question that appears in answer to the runner's own Ctrl-C must hold the
// cue, and the runner must not interrupt a second time.
func TestQuestionAfterInterruptHoldsCue(t *testing.T) {
	_, rt := newRetirementRuntime(t)
	rt.opts.InterruptPolicy = interruptAlways
	neverIdle(rt)
	rec := recordPTY(t, rt)

	a := receiveQueuedWake(t, rt, false)
	done := make(chan bool, 1)
	go func() { done <- rt.waitForInjectionWindow(a) }()
	waitUntil(t, 2*time.Second, func() bool { return rec.String() == "\x03" }, "the configured Ctrl-C was not sent")
	rt.noteOutput([]byte("Interrupt the running command? [y/N] "))
	select {
	case <-done:
		t.Fatal("the wait ended although the interrupt raised a question")
	case <-time.After(900 * time.Millisecond):
	}
	rt.noteInput([]byte("n"))
	goIdle(rt)
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("the wait gave up after the question was answered")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the wait did not resume after the question was answered")
	}
	if got := rec.String(); got != "\x03" {
		t.Fatalf("runner typed %q, want exactly one Ctrl-C", got)
	}
}

// The wiring: what the PTY prints reaches the tail, and what a person types
// answers the question.
func TestTerminalCopyLoopsFeedTheQuestionCheck(t *testing.T) {
	_, rt := newRetirementRuntime(t)

	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	origOut, origIn := os.Stdout, os.Stdin
	t.Cleanup(func() {
		os.Stdout, os.Stdin = origOut, origIn
		_ = devNull.Close()
	})
	os.Stdout = devNull

	screenR, screenW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rt.ptmx = screenR
	outDone := make(chan struct{})
	go func() { defer close(outDone); rt.copyPTYOutput() }()
	if _, err := screenW.WriteString(claudeQuestion); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 2*time.Second, rt.questionVisible, "output read from the PTY did not reach the question check")
	_ = screenW.Close()
	<-outDone
	rt.closePTY()

	keysR, keysW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin = keysR
	rec := recordPTY(t, rt)
	inDone := make(chan struct{})
	go func() { defer close(inDone); rt.copyInput() }()
	if _, err := keysW.WriteString("\x1b[B"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 2*time.Second, func() bool { return rec.String() == "\x1b[B" }, "typed input did not reach the PTY")
	if !rt.questionVisible() {
		t.Fatal("an arrow key cleared the question")
	}
	if _, err := keysW.WriteString("1"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 2*time.Second, func() bool { return !rt.questionVisible() }, "an answering key did not clear the question")
	_ = keysW.Close()
	<-inDone
	_ = keysR.Close()
}
