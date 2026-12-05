// Input-side classification only. The original bytes always go straight to the PTY.
package cli

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

const (
	loneEscapeDelay = 100 * time.Millisecond
	submitWindow    = 5 * time.Second
)

var emptySubmitTime = time.Unix(1, 0)

type inputState uint8

const (
	inputPlain inputState = iota
	inputEscape
	inputCSI
	inputSS3
	inputString
	inputStringEscape
	inputMouse
)

type runnerInput struct {
	submitPath string // empty on wrappers without a working submit hook
	since      time.Time
	lastKey    time.Time
	enter      bool
	backslash  bool

	state      inputState
	params     []byte // bounded CSI parameters, never ordinary draft text
	overflow   bool
	stringBEL  bool
	mouseLeft  int
	paste      bool
	pasteMatch int
	sequenceAt time.Time
}

func promptSubmitPath(cfg *loop.Config, id, session string) string {
	sum := sha256.Sum256([]byte(session))
	return filepath.Join(cfg.AgentStateDir(id), fmt.Sprintf("prompt-submit-%x", sum[:16]))
}

// Only the runner creates the session marker. One local metadata update in
// the submit hook precedes all mailbox I/O, including Muse's remote self-check.
func recordPromptSubmit(cfg *loop.Config, id string, stamp time.Time) {
	self := os.Getenv("AGENTCHUTE_AGENT_ID")
	if self == "" || (id != "" && id != self) || loop.ValidateAgentID(self) != nil {
		return
	}
	if session := resolveGuardSession(); session != "" {
		_ = os.Chtimes(promptSubmitPath(cfg, self, session), stamp, stamp)
	}
}

func claudePrefilled(args []string) bool {
	var deepLink, encoded bool
	for i, arg := range args {
		if arg == "--" {
			break
		}
		name, value, assigned := strings.Cut(arg, "=")
		if !assigned && i+1 < len(args) {
			value = args[i+1]
		}
		switch name {
		case "--prefill":
			if value != "" {
				return true
			}
		case "--prefill-b64":
			encoded = value != ""
		case "--deep-link-origin":
			deepLink = true
		}
	}
	return deepLink && encoded
}

func (r *runnerRuntime) startInputTracking() {
	if !r.opts.Guarded || len(r.opts.WrapperArgs) == 0 {
		return
	}
	spec, ok := wrapperSpecForName(filepath.Base(r.opts.WrapperArgs[0]))
	if !ok || (spec.Key != "claude" && spec.Key != "codex" && spec.Key != "muse") {
		return
	}
	d := &r.input
	d.submitPath = promptSubmitPath(r.cfg, r.opts.AgentID, r.channel.Token())
	// Only this runner creates the marker. A late hook from a dead session
	// cannot recreate it or release a different runner. No per-hook fsync.
	f, err := os.OpenFile(d.submitPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		err = f.Close()
		if err == nil {
			// File creation itself is not a submission.
			err = os.Chtimes(d.submitPath, emptySubmitTime, emptySubmitTime)
		}
	}
	if err != nil {
		r.logf("agentchute serve: prompt-submission marker: %v\n", err)
	}
	if spec.Key == "claude" && claudePrefilled(r.opts.WrapperArgs[1:]) {
		d.key(time.Now(), false, false)
	}
}

// A partial escape sequence might be a key; keep the PTY free of injected
// bytes until its classification is known. Preserve an earlier dirty draft.
func (d *runnerInput) pausedSince() time.Time {
	if !d.since.IsZero() {
		return d.since
	}
	return d.sequenceAt
}

func (d *runnerInput) key(now time.Time, enter, backslash bool) {
	if d.since.IsZero() {
		d.since = now
	}
	d.enter = enter && !d.backslash
	d.backslash = backslash
	d.lastKey = now
}

func (d *runnerInput) expireAmbiguousEscape(now time.Time) {
	// ESC followed by a string introducer can also be a single Alt key chord.
	open := d.state == inputEscape || d.state == inputString || d.state == inputStringEscape
	if open && now.Sub(d.sequenceAt) >= loneEscapeDelay {
		d.key(d.sequenceAt, false, false)
		d.state, d.sequenceAt = inputPlain, time.Time{}
	}
}

func (d *runnerInput) observe(data []byte, now time.Time) {
	d.expireAmbiguousEscape(now)
	for _, b := range data {
		if d.paste {
			// Only the end delimiter is special inside a paste, including
			// when the delimiter is split over multiple stdin reads.
			if b == bracketedPasteEnd[d.pasteMatch] {
				d.pasteMatch++
				if d.pasteMatch == len(bracketedPasteEnd) {
					d.paste, d.pasteMatch = false, 0
					d.sequenceAt = time.Time{}
				}
				continue
			}
			d.key(now, false, false)
			d.pasteMatch = 0
			if b == bracketedPasteEnd[0] {
				d.pasteMatch = 1
			}
			continue
		}
		switch d.state {
		case inputString, inputStringEscape:
			if (d.stringBEL && b == 7) || (d.state == inputStringEscape && b == '\\') {
				d.state = inputPlain
			} else if b == 0x1b {
				d.state = inputStringEscape
			} else {
				d.state = inputString
			}
		case inputMouse:
			if d.mouseLeft == 3 && b >= 32 {
				d.mouse(int(b)-32, now)
			}
			d.mouseLeft--
			if d.mouseLeft == 0 {
				d.state = inputPlain
			}
		case inputEscape:
			switch b {
			case '[':
				d.state = inputCSI
				d.params, d.overflow = d.params[:0], false
			case 'O':
				d.state = inputSS3
				d.params, d.overflow = d.params[:0], false
			case ']', 'P', '_', '^', 'X':
				d.stringBEL = b == ']'
				d.state = inputString
			case 0x1b:
				d.key(now, false, false)
			default:
				d.state = inputPlain
				d.key(now, false, false) // Alt+key, including Alt+Enter
			}
		case inputCSI, inputSS3:
			if b >= 0x20 && b <= 0x3f {
				if len(d.params) < 96 {
					d.params = append(d.params, b)
				} else {
					d.overflow = true
				}
				continue
			}
			ss3 := d.state == inputSS3
			d.state = inputPlain
			d.finishCSI(b, ss3, now)
			if b == 0x1b {
				d.state = inputEscape
			}
		default:
			if b == 0x1b {
				d.state = inputEscape
				d.sequenceAt = now
			} else {
				d.key(now, b == '\r', b == '\\')
			}
		}
		if d.state == inputPlain && !d.paste {
			d.sequenceAt = time.Time{}
		}
	}
}

func (d *runnerInput) mouse(button int, now time.Time) {
	// The low two bits name the button; bits 2–4 are modifiers.
	if button&^0x1c == 1 || button&^0x1c == 2 {
		d.key(now, false, false)
	}
}

func (d *runnerInput) finishCSI(final byte, ss3 bool, now time.Time) {
	p := string(d.params)
	if !ss3 {
		if final == 'M' && p == "" {
			d.state, d.mouseLeft = inputMouse, 3
			return
		}
		if final == 'M' || final == 'm' {
			raw, _, coords := strings.Cut(strings.TrimPrefix(p, "<"), ";")
			if button, err := strconv.Atoi(raw); err == nil && coords && final == 'M' {
				if !strings.HasPrefix(p, "<") {
					button -= 32
				} // urxvt
				d.mouse(button, now)
			}
			return
		}
		// Private CSI and unrecognized finals are terminal reports. In
		// particular, row-1 cursor reports share the legacy modified-F3 bytes.
		if (len(p) > 0 && strings.ContainsRune("?<>=", rune(p[0]))) || !strings.ContainsRune("~uABCDEFHPQSZ", rune(final)) {
			return
		}
		if final == '~' {
			switch p {
			case "200":
				d.paste = true
				return
			case "201":
				return
			}
		}
	}
	code, tail, _ := strings.Cut(p, ";")
	modEvent, _, _ := strings.Cut(tail, ";")
	mod, event, _ := strings.Cut(modEvent, ":")
	if event == "3" {
		return
	} // kitty key release, including arrows and F-keys
	base, _, _ := strings.Cut(code, ":")
	plain := !ss3 && !d.overflow && final == 'u' && (mod == "" || mod == "1") && (event == "" || event == "1")
	d.key(now, (plain && base == "13") || (final == '~' && p == "27;1;13"), plain && base == "92")
}
