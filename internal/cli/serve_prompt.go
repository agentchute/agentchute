package cli

import (
	"regexp"
	"strings"
	"sync"
	"time"
)

// The runner types its cue when the terminal has been quiet. A permission or
// choice question is quiet too, and the cue ends in Enter, so typing there
// would answer the question. This file is the best-effort check that holds the
// cue (and the configured Ctrl-C) while such a question appears to be on
// screen. It reads the wrapper's output as a stream of text; it does not model
// the screen, and it knows a few common shapes, not every host's dialogs. A
// missed question gets the cue as before. A false match holds the wake until
// a key is pressed or more output arrives; the mail stays in the inbox.

const (
	// screenTailBytes is how much of the wrapper's latest output is kept.
	screenTailBytes = 8 << 10
	// questionLines is how many of the last non-empty lines may hold a menu.
	// The host's ordinary input box takes about half of them, so prose above
	// it is mostly out of reach.
	questionLines = 8
	// menuCursors are the marks hosts put beside the selected menu option.
	// Plain ">" is left out: it also starts quoted and echoed text.
	menuCursors = "❯›●◉▶▸➤→"
)

var (
	// optionRE is one numbered menu line: marks and borders, a number, text.
	optionRE = regexp.MustCompile(`^([^\pL\pN]*)\d{1,2}[.)]\s*(\S.*)$`)
	// answerRE is how an option of a permission question starts.
	answerRE = regexp.MustCompile(`(?i)^(yes|no|allow|deny|approve|reject|accept|decline|cancel|proceed|trust)\b`)
	// yesNoRE is a line that ends by asking for y or n.
	yesNoRE = regexp.MustCompile(`(?i)[\[(]\s*y(es)?\s*/\s*n(o)?\s*[\])]\s*[?:]?$`)
	// keyHints close a dialog that Enter would confirm.
	keyHints = []string{"esc to cancel", "enter to confirm", "enter to select"}
)

// screenTail is the last few KiB the wrapper printed. The zero value is ready.
type screenTail struct {
	mu  sync.Mutex
	buf []byte
	// gen counts changes; the verdict is cached for the generation it judged,
	// so a quiet screen is examined once however long a wake waits on it.
	gen        uint64
	judged     bool
	judgedGen  uint64
	isQuestion bool
}

// write appends output. It is on the terminal copy path: one bounded copy and
// no allocation after the first call.
func (s *screenTail) write(p []byte) {
	if len(p) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buf == nil {
		s.buf = make([]byte, 0, 2*screenTailBytes)
	}
	switch {
	case len(p) >= screenTailBytes:
		s.buf = append(s.buf[:0], p[len(p)-screenTailBytes:]...)
	case len(s.buf)+len(p) > cap(s.buf):
		keep := screenTailBytes - len(p)
		s.buf = s.buf[:copy(s.buf, s.buf[len(s.buf)-keep:])]
		s.buf = append(s.buf, p...)
	default:
		s.buf = append(s.buf, p...)
	}
	s.gen++
}

// reset forgets what was printed: a key press has answered it.
func (s *screenTail) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf = s.buf[:0]
	s.gen++
}

// snapshot returns a copy of the kept output.
func (s *screenTail) snapshot() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *screenTail) snapshotLocked() []byte {
	tail := s.buf
	if len(tail) > screenTailBytes {
		tail = tail[len(tail)-screenTailBytes:]
	}
	return append([]byte(nil), tail...)
}

// hasQuestion reports whether the kept output ends in a visible question.
func (s *screenTail) hasQuestion() bool {
	s.mu.Lock()
	if s.judged && s.judgedGen == s.gen {
		q := s.isQuestion
		s.mu.Unlock()
		return q
	}
	gen, raw := s.gen, s.snapshotLocked()
	s.mu.Unlock()

	q := visibleQuestion(raw)

	s.mu.Lock()
	s.judged, s.judgedGen, s.isQuestion = true, gen, q
	s.mu.Unlock()
	return q
}

// visibleQuestion reports whether terminal output ends in something that
// waits for a choice: a line asking for y or n, a key hint that Enter
// confirms, or a numbered menu that carries a selection mark and offers a
// permission answer. Numbered Yes/No prose has no selection mark, and a
// question in prose sits above the host's input box, so neither matches.
func visibleQuestion(raw []byte) bool {
	lines := lastLines(plainText(raw), questionLines)
	if len(lines) == 0 {
		return false
	}
	last := lines[len(lines)-1]
	if yesNoRE.MatchString(last) {
		return true
	}
	// A hint quoted in the answer above a short input box must not hold
	// subsequent unattended wakes. Only match the dialog's final line.
	lower := strings.ToLower(last)
	for _, hint := range keyHints {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	options, marked, answers := 0, false, false
	for _, line := range lines {
		m := optionRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		options++
		marked = marked || strings.ContainsAny(m[1], menuCursors)
		answers = answers || answerRE.MatchString(m[2])
	}
	return options >= 2 && marked && answers
}

// lastLines returns the last k non-empty lines of text, trimmed, oldest first.
func lastLines(text string, k int) []string {
	lines := make([]string, 0, k)
	for len(text) > 0 && len(lines) < k {
		cut := strings.LastIndexByte(text, '\n')
		if line := strings.TrimSpace(text[cut+1:]); line != "" {
			lines = append(lines, line)
		}
		if cut < 0 {
			break
		}
		text = text[:cut]
	}
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}
	return lines
}

// plainText removes terminal control sequences from raw output. Moves between
// rows become line breaks, so a screen drawn by cursor addressing still reads
// as lines; moves along a row become a space. A screen clear or a switch of
// screen buffer drops everything printed before it.
func plainText(raw []byte) string {
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case c == 0x1b:
			n, final, params := escapeSequence(raw[i:])
			i += n - 1
			switch final {
			case 'A', 'B', 'E', 'F', 'H', 'f', 'd':
				out = append(out, '\n')
			case 'C', 'G':
				out = append(out, ' ')
			case 'J':
				if p := string(params); p == "2" || p == "3" {
					out = out[:0]
				}
			case 'h', 'l':
				if p := string(params); p == "?1049" || p == "?1047" || p == "?47" {
					out = out[:0]
				}
			}
		case c == '\n':
			out = append(out, '\n')
		case c == '\r':
			if i+1 >= len(raw) || raw[i+1] != '\n' {
				out = append(out, '\n')
			}
		case c == '\t':
			out = append(out, ' ')
		case c < 0x20 || c == 0x7f:
		default:
			out = append(out, c)
		}
	}
	return string(out)
}

// escapeSequence measures the control sequence that starts with the ESC at
// p[0]. For a complete CSI sequence it also returns the final byte and the
// parameter bytes. A sequence cut off by the end of p is returned as far as
// it goes, with no final byte.
func escapeSequence(p []byte) (n int, final byte, params []byte) {
	if len(p) < 2 {
		return len(p), 0, nil
	}
	switch p[1] {
	case '[':
		j := 2
		for j < len(p) && p[j] >= 0x20 && p[j] <= 0x3f {
			j++
		}
		if j == len(p) {
			return j, 0, nil
		}
		return j + 1, p[j], p[2:j]
	case ']', 'P', '_', '^', 'X': // strings: ended by BEL or ESC \
		for j := 2; j < len(p); j++ {
			if p[j] == 0x07 {
				return j + 1, 0, nil
			}
			if p[j] == 0x1b && j+1 < len(p) && p[j+1] == '\\' {
				return j + 2, 0, nil
			}
		}
		return len(p), 0, nil
	case 'O', '(', ')', '*', '+', '#', '%': // one more byte follows
		return min(3, len(p)), 0, nil
	}
	return 2, 0, nil
}

// keystroke reports whether terminal input holds a key press that can answer
// a question. Arrow keys, and the reports a terminal sends unasked (focus
// changes, cursor position, colours, mouse moves), are control sequences and
// do not count; Enter, Esc, text and enhanced-keyboard keys do.
func keystroke(p []byte) bool {
	for i := 0; i < len(p); i++ {
		if p[i] != 0x1b {
			return true
		}
		n, final, params := escapeSequence(p[i:])
		switch {
		case n == 1: // Esc
			return true
		case p[i+1] == '[':
			// CSI ? ... u reports the keyboard mode without a key press.
			if final == 'u' && (len(params) == 0 || params[0] != '?') {
				return true
			}
		case n == 2: // Esc, then another key
			return true
		}
		i += n - 1
	}
	return false
}

// noteOutput records that the wrapper printed p.
func (r *runnerRuntime) noteOutput(p []byte) {
	r.lastOutputUnixNano.Store(time.Now().UnixNano())
	r.screen.write(p)
}

// noteInput records that a person typed p. A key press answers whatever was
// on screen, so the text printed before it no longer counts as a question.
func (r *runnerRuntime) noteInput(p []byte) {
	r.lastInputUnixNano.Store(time.Now().UnixNano())
	if keystroke(p) {
		r.screen.reset()
	}
}

// questionVisible reports whether the wrapper appears to be waiting at a
// permission or choice question.
func (r *runnerRuntime) questionVisible() bool {
	return r.screen.hasQuestion()
}
