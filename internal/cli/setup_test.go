package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

func TestSetupRunnerInstallsAllFourShimsRegardlessOfDetection(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	mustWrite(t, filepath.Join(root, "AGENTCHUTE.md"), []byte("# AGENTCHUTE.md\n<!-- agentchute-spec v1 -->\nlong specification\n"))
	home := t.TempDir()
	realDir := filepath.Join(t.TempDir(), "real")
	mustMkdir(t, realDir)
	realCodex := filepath.Join(realDir, "codex")
	mustWrite(t, realCodex, []byte("#!/bin/sh\nexit 0\n"))
	if err := os.Chmod(realCodex, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", realDir)
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")
	profile := filepath.Join(home, ".zshrc")

	withCwd(t, root, func() {
		for i := 0; i < 2; i++ {
			if err := cmdSetup([]string{
				"--wake", "runner",
				"--wrappers", "all",
				"--profile", profile,
				"--yes",
			}); err != nil {
				t.Fatalf("cmdSetup run %d: %v", i+1, err)
			}
		}
	})

	spec := string(mustRead(t, filepath.Join(root, "AGENTCHUTE.md")))
	if spec != embeddedSpecContent || !strings.HasPrefix(spec, "# AGENTCHUTE.md\n<!-- agentchute-spec v2 -->\n") {
		t.Fatal("setup did not install the canonical v2 specification")
	}
	if _, err := os.Stat(filepath.Join(root, ".codex", "hooks.json")); err != nil {
		t.Fatalf("codex hooks not installed: %v", err)
	}

	// INVARIANT (v0.8.8): runner mode installs the single wrapper-agnostic `ac`
	// dispatcher (no per-wrapper ac-* launchers, no same-name aliases).
	acPath := filepath.Join(home, ".agentchute", "bin", "ac")
	acData, err := os.ReadFile(acPath)
	if err != nil {
		t.Fatalf("ac dispatcher not installed: %v", err)
	}
	if !strings.Contains(string(acData), "dispatch --shim-dir") {
		t.Fatalf("ac dispatcher does not exec `agentchute dispatch`:\n%s", acData)
	}
	for _, name := range []string{"ac-claude", "ac-codex", "ac-gemini", "ac-grok", "claude", "claude-code", "codex", "gemini", "gemini-cli", "grok"} {
		if _, err := os.Stat(filepath.Join(home, ".agentchute", "bin", name)); !os.IsNotExist(err) {
			t.Fatalf("legacy launcher/alias %s should not be installed: %v", name, err)
		}
	}
	data, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(data), setupPathBlockBegin); count != 1 {
		t.Fatalf("profile block count = %d, want 1\n%s", count, data)
	}
	exe, _ := os.Executable()
	if !strings.Contains(string(data), setupPathExpr(filepath.Dir(exe))) {
		t.Fatalf("profile lost the dispatcher's binary directory:\n%s", data)
	}
}

func TestSetupPathKeepsBinaryAfterInstallerBlock(t *testing.T) {
	for _, shell := range []string{"bash", "fish"} {
		t.Run(shell, func(t *testing.T) {
			bin, err := exec.LookPath(shell)
			if err != nil {
				t.Skip(err)
			}
			home := t.TempDir()
			t.Setenv("HOME", home)
			binaryDir, shimDir := filepath.Join(home, ".local", "bin"), filepath.Join(home, ".agentchute", "bin")
			profile := filepath.Join(home, ".bash_profile")
			if shell == "fish" {
				profile = filepath.Join(home, ".config", "fish", "config.fish")
			}
			for _, path := range []string{filepath.Join(binaryDir, "agentchute"), filepath.Join(shimDir, "ac")} {
				mustWrite(t, path, []byte("#!/bin/sh\nexit 0\n"))
				if err := os.Chmod(path, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for _, existing := range []string{"# user profile\n", "# agentchute PATH entry for binary ($HOME/.local/bin) begin\n# legacy\n# agentchute PATH entry for binary ($HOME/.local/bin) end\n"} {
				mustWrite(t, profile, []byte(existing))
				if err := setupWritePathBlock(profile, binaryDir, shimDir); err != nil {
					t.Fatal(err)
				}
				first := string(mustRead(t, profile))
				if err := setupWritePathBlock(profile, binaryDir, shimDir); err != nil {
					t.Fatal(err)
				}
				if string(mustRead(t, profile)) != first || strings.Contains(first, installShPathMarkerPrefix) {
					t.Fatal("profile rewrite is not idempotent or retained the installer block")
				}
			}
			for _, path := range []string{"/usr/bin:/bin", "/usr/bin:/bin:" + binaryDir} {
				cmd := exec.Command(bin, "-lc", "source "+shellQuote(profile)+"; command -v ac; command -v agentchute; /usr/bin/printenv PATH")
				cmd.Env = []string{"HOME=" + home, "PATH=" + path, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config")}
				out, err := cmd.CombinedOutput()
				lines := strings.Split(strings.TrimSpace(string(out)), "\n")
				if err != nil || len(lines) != 3 || lines[0] != filepath.Join(shimDir, "ac") || lines[1] != filepath.Join(binaryDir, "agentchute") {
					t.Fatalf("fresh login shell: %v\n%s", err, out)
				}
				if strings.Count(lines[2], binaryDir) != 1 || strings.Count(lines[2], shimDir) != 1 {
					t.Fatalf("PATH entries duplicated: %s", lines[2])
				}
			}
		})
	}
}

// #234: with --no-profile, the PATH hint must name every directory the
// managed block would have written (#232) that is missing from PATH — the
// binary's own directory included — and stay byte-identical when only the
// shim dir is missing.
func TestSetupNoProfilePathHintNamesMissingDirs(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Dir(exe)
	shimDir := filepath.Join(t.TempDir(), ".agentchute", "bin")
	if samePath(binDir, shimDir) {
		t.Skip("test binary lives in the shim dir; dirs not distinguishable")
	}
	sep := string(os.PathListSeparator)
	cases := []struct {
		name string
		path string
		want string
	}{
		{
			name: "binary dir missing names both",
			path: "/usr/bin" + sep + "/bin",
			want: fmt.Sprintf("warning: add %s to PATH\nwarning: add %s to PATH\n", binDir, shimDir),
		},
		{
			name: "binary dir present leaves hint unchanged",
			path: "/usr/bin" + sep + binDir,
			want: fmt.Sprintf("warning: add %s to PATH\n", shimDir),
		},
		{
			name: "both present stays silent",
			path: binDir + sep + shimDir,
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PATH", tc.path)
			out, err := captureStdout(t, func() error {
				return setupEnsureShimPath(setupOptions{ShimDir: shimDir, NoProfile: true})
			})
			if err != nil {
				t.Fatal(err)
			}
			if out != tc.want {
				t.Fatalf("PATH=%q hint = %q, want %q", tc.path, out, tc.want)
			}
		})
	}
}

func TestNormalizeSetupWakeCombinations(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		// Pull-only redesign: runner is the only installable wake path. Every other
		// value — including the removed all/both/tmux/herdr aliases and any combo —
		// is rejected.
		{in: "runner", want: "runner"},
		{in: "RUNNER", want: "runner"}, // case-insensitive
		{in: " runner ", want: "runner"},
		{in: "runner,runner", wantErr: true}, // combos no longer accepted
		{in: "all", wantErr: true},           // removed alias
		{in: "both", wantErr: true},          // removed alias
		{in: "tmux", wantErr: true},          // adapter removed
		{in: "herdr", wantErr: true},         // adapter removed
		{in: "runner,tmux", wantErr: true},
		{in: "", wantErr: true},
		{in: ",", wantErr: true},
		{in: "bogus", wantErr: true},
	}
	for _, tc := range cases {
		got, err := normalizeSetupWake(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("normalizeSetupWake(%q): expected error, got %q", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("normalizeSetupWake(%q): unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("normalizeSetupWake(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRemoveInstallShPathBlocks(t *testing.T) {
	legacyZsh := `export FOO=bar

# agentchute PATH entry for binary ($HOME/.local/bin) begin
case "$PATH" in
  "$HOME/.local/bin:"*) ;;
  *) export PATH="$HOME/.local/bin:$PATH" ;;
esac
# agentchute PATH entry for binary ($HOME/.local/bin) end

alias ll='ls -la'
`
	out, changed := removeInstallShPathBlocks(legacyZsh)
	if !changed {
		t.Fatalf("expected legacy block to be removed")
	}
	if strings.Contains(out, installShPathMarkerPrefix) {
		t.Fatalf("install.sh marker survived removal:\n%s", out)
	}
	if !strings.Contains(out, "export FOO=bar") || !strings.Contains(out, "alias ll='ls -la'") {
		t.Fatalf("surrounding content lost:\n%s", out)
	}

	// fish-style legacy region plus a second region (binary + launcher shims).
	legacyFish := `# agentchute PATH entry for binary ($HOME/.local/bin) begin
if test "$PATH[1]" != $HOME/.local/bin
    set -gx PATH $HOME/.local/bin $PATH
end
# agentchute PATH entry for binary ($HOME/.local/bin) end
# agentchute PATH entry for launcher shims ($HOME/.agentchute/bin) begin
if test "$PATH[1]" != $HOME/.agentchute/bin
    set -gx PATH $HOME/.agentchute/bin $PATH
end
# agentchute PATH entry for launcher shims ($HOME/.agentchute/bin) end
`
	out, changed = removeInstallShPathBlocks(legacyFish)
	if !changed {
		t.Fatalf("expected fish legacy blocks removed")
	}
	if strings.Contains(out, installShPathMarkerPrefix) {
		t.Fatalf("install.sh markers survived removal:\n%q", out)
	}

	// No legacy region → no change.
	clean := "export PATH=\"/usr/bin:$PATH\"\n"
	if out, changed = removeInstallShPathBlocks(clean); changed || out != clean {
		t.Fatalf("clean profile mutated: changed=%v out=%q", changed, out)
	}
}

// replaceSetupBlock must collapse a pre-existing install.sh region into the
// single setup-managed region (one managed PATH block, not two).
func TestReplaceSetupBlockSupersedesInstallShRegion(t *testing.T) {
	existing := `# agentchute PATH entry for binary ($HOME/.local/bin) begin
case "$PATH" in
  "$HOME/.local/bin:"*) ;;
  *) export PATH="$HOME/.local/bin:$PATH" ;;
esac
# agentchute PATH entry for binary ($HOME/.local/bin) end
`
	block := setupRenderPathBlock("/home/u/.zshrc", "/home/u/.agentchute/bin")
	out := replaceSetupBlock(existing, block)
	if strings.Contains(out, installShPathMarkerPrefix) {
		t.Fatalf("install.sh region not superseded:\n%s", out)
	}
	if n := strings.Count(out, setupPathBlockBegin); n != 1 {
		t.Fatalf("setup block count = %d, want 1:\n%s", n, out)
	}
}

func TestSetupShimWrappersForWake(t *testing.T) {
	// runner is the only wake path: it installs all six shims.
	if got := setupShimWrappers("runner"); len(got) != 6 {
		t.Errorf(`setupShimWrappers("runner") = %v, want all 6`, got)
	}
	if !setupNeedsShims("runner") {
		t.Errorf(`setupNeedsShims("runner") = false, want true`)
	}
	// Any non-runner value installs nothing (and is rejected upstream by
	// normalizeSetupWake anyway).
	for _, wake := range []string{"", "tmux", "herdr", "bogus"} {
		if got := setupShimWrappers(wake); got != nil {
			t.Errorf("setupShimWrappers(%q) = %v, want nil", wake, got)
		}
		if setupNeedsShims(wake) {
			t.Errorf("setupNeedsShims(%q) = true, want false", wake)
		}
	}
}

// Pins the read-time wake normalization in BOTH state readers: runner is the only
// wake path, so a legacy persisted `wake:"both"` (or any other value) resolves to
// runner on read. If the `state.Wake = setupWakeRunner` assignments are removed,
// these reads return raw "both" and this fails.
func TestReadSetupStateCanonicalizesLegacyBothWake(t *testing.T) {
	// Pool state reader.
	root := t.TempDir()
	cfg := &loop.Config{ControlRepo: root, LoopDir: filepath.Join(root, "loop")}
	stateDir := filepath.Join(cfg.LoopDir, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(stateDir, "setup.json"), []byte(`{"version":1,"wake":"both","wrappers":["codex"]}`))
	pool, err := readSetupPoolState(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if pool.Wake != "runner" {
		t.Fatalf("readSetupPoolState legacy both Wake = %q, want canonical runner", pool.Wake)
	}

	// Global state reader (XDG path).
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	gpath := filepath.Join(home, ".config", "agentchute", "setup.json")
	if err := os.MkdirAll(filepath.Dir(gpath), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, gpath, []byte(`{"version":1,"wake":"both","wrappers":["codex"],"shims_installed":true}`))
	global, err := readSetupGlobalState()
	if err != nil {
		t.Fatal(err)
	}
	if global.Wake != "runner" {
		t.Fatalf("readSetupGlobalState legacy both Wake = %q, want canonical runner", global.Wake)
	}
}

// The v0.8.8 dispatcher_installed flag must survive a write/read round-trip and
// serialize under its documented JSON key.
func TestSetupGlobalStateDispatcherInstalledRoundTrips(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	in := setupGlobalState{
		Version:             1,
		Wake:                "runner",
		Wrappers:            []string{"codex"},
		ShimsInstalled:      true,
		DispatcherInstalled: true,
	}
	if err := writeSetupGlobalState(in); err != nil {
		t.Fatal(err)
	}
	got, err := readSetupGlobalState()
	if err != nil {
		t.Fatal(err)
	}
	if !got.DispatcherInstalled {
		t.Fatalf("DispatcherInstalled did not round-trip: %+v", got)
	}
	raw, err := os.ReadFile(filepath.Join(home, ".config", "agentchute", "setup.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"dispatcher_installed": true`) {
		t.Fatalf("setup.json missing dispatcher_installed key:\n%s", raw)
	}
}

func TestSetupHelpAndInvalidWakeRunnerOnly(t *testing.T) {
	help := setupHelp()
	for _, want := range []string{
		"--wake runner",
		"runner is the only supported wake path",
		"tmux/herdr wake adapters",
	} {
		if !strings.Contains(help, want) {
			t.Fatalf("setup help missing %q:\n%s", want, help)
		}
	}

	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	withCwd(t, root, func() {
		err := cmdSetup([]string{"--wake", "bogus", "--wrappers", "none", "--yes"})
		if err == nil {
			t.Fatal("expected invalid wake error")
		}
		if !strings.Contains(err.Error(), "the only supported wake path is runner") {
			t.Fatalf("invalid wake error should name runner as the only supported path, got %v", err)
		}
	})
}

func TestSetupInvalidatesServeLeasesAndPreservesRegistrations(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	agentsDir := filepath.Join(root, ".agentchute", "loop", "agents")
	mustMkdir(t, agentsDir)
	registrationPath := filepath.Join(agentsDir, "codex-agentchute.md")
	registration := []byte("---\nagent_id: codex-agentchute\nvendor: openai\ncontrol_repo: " + root + "\nhost: test\nlast_seen: 2026-01-01T00:00:00Z\nstatus: active\n---\n")
	mustWrite(t, registrationPath, registration)
	mustWrite(t, filepath.Join(agentsDir, "codex.example.md"), []byte("tracked example\n"))
	mustWrite(t, filepath.Join(agentsDir, "README.md"), []byte("format reference\n"))
	cfg := &loop.Config{ControlRepo: root, LoopDir: filepath.Join(root, ".agentchute", "loop")}
	lease, err := loop.AcquireServeLease(cfg, "codex-agentchute")
	if err != nil {
		t.Fatal(err)
	}

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--yes"}); err != nil {
			t.Fatal(err)
		}
	})

	gotRegistration, err := os.ReadFile(registrationPath)
	if err != nil {
		t.Fatalf("registration should be preserved by setup: %v", err)
	}
	if string(gotRegistration) != string(registration) {
		t.Fatalf("registration changed during setup:\ngot:  %s\nwant: %s", gotRegistration, registration)
	}
	if err := loop.RenewLease(lease); !errors.Is(err, loop.ErrFenced) {
		t.Fatalf("old lease after setup = %v, want ErrFenced", err)
	}
	for _, keep := range []string{"codex.example.md", "README.md"} {
		if _, err := os.Stat(filepath.Join(agentsDir, keep)); err != nil {
			t.Fatalf("%s should be preserved: %v", keep, err)
		}
	}
}

// C9: --stale-after round-trips through the pool's state/setup.json, and a
// resync (no --stale-after passed) preserves the prior value rather than
// silently reverting it to the 1h default.
// codex re-gate blocker 1 (2026-08-12): `--wrappers all` with zero wrappers
// detected on PATH must also record a non-nil empty list — null must stay
// legacy-only, or a later update would wrongly adopt an out-of-membership
// hook file as membership.
func TestSetupAllZeroDetectedRecordsEmptyNotNull(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin") // no wrappers detectable
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "all", "--yes"}); err != nil {
			t.Fatal(err)
		}
	})
	cfg, err := loop.Discover(loop.DiscoverOpts{Cwd: root})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := readSetupPoolState(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if pool.Wrappers == nil || len(pool.Wrappers) != 0 {
		t.Fatalf("zero-detected `--wrappers all` must record a non-nil empty list; got %#v", pool.Wrappers)
	}

	// And update must not adopt an out-of-membership hook file over it.
	mustWriteCanonicalHook(t, root, "claude-code")
	withCwd(t, root, func() {
		stdout, stderr, err := captureStdoutStderr(t, func() error {
			return cmdUpdate([]string{"--version", "v0.5.0", "--dry-run"})
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stdout, "--wrappers none") {
			t.Fatalf("recorded empty membership must replay `--wrappers none`; got:\n%s", stdout)
		}
		if strings.Contains(stderr, "adopt") {
			t.Fatalf("recorded empty membership must not be adopted over; got stderr:\n%s", stderr)
		}
	})
}

func TestSetupStaleAfterRoundTripsThroughPoolState(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--stale-after", "45m", "--yes"}); err != nil {
			t.Fatal(err)
		}
	})
	cfg, err := loop.Discover(loop.DiscoverOpts{Cwd: root})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := readSetupPoolState(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if pool.StaleAfter != "45m" {
		t.Fatalf("StaleAfter = %q, want 45m", pool.StaleAfter)
	}
	if got := loop.StaleAfter(cfg); got != 45*time.Minute {
		t.Fatalf("loop.StaleAfter(cfg) = %v, want 45m", got)
	}
	// 2026-08-12: an explicit `--wrappers none` records as non-nil empty
	// (`"wrappers": []`), distinguishable from the null of state predating
	// wrapper recording — update's membership adoption keys on this.
	if pool.Wrappers == nil || len(pool.Wrappers) != 0 {
		t.Fatalf("explicit none must record a non-nil empty wrapper list; got %#v", pool.Wrappers)
	}
	rawState, err := os.ReadFile(filepath.Join(cfg.LoopDir, "state", "setup.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawState), `"wrappers": []`) {
		t.Fatalf("setup.json must serialize explicit none as []; got:\n%s", rawState)
	}

	// Resync without --stale-after: the prior value must survive, not revert
	// to the 1h default.
	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--yes"}); err != nil {
			t.Fatal(err)
		}
	})
	pool, err = readSetupPoolState(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if pool.StaleAfter != "45m" {
		t.Fatalf("resync StaleAfter = %q, want 45m preserved", pool.StaleAfter)
	}
}

// C9: an invalid --stale-after value is rejected before any write.
func TestSetupRejectsInvalidStaleAfter(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	withCwd(t, root, func() {
		err := cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--stale-after", "not-a-duration", "--yes"})
		if err == nil {
			t.Fatal("expected an error for an invalid --stale-after value")
		}
	})
}

// v2.5 plan B5: the detached poller and session ancestry are deleted, so
// setup reset no longer touches poller.json/session.json at all (they are
// not even in setupRuntimeStatePaths's list anymore) — only the runner is
// stopped+removed. owed.json (an unrelated ledger) stays preserved either way.
func TestSetupResetsRunnerStateButPreservesPendingReplies(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	loopDir := filepath.Join(root, ".agentchute", "loop")
	agentsDir := filepath.Join(loopDir, "agents")
	mustMkdir(t, agentsDir)
	mustWrite(t, filepath.Join(agentsDir, "codex-agentchute.md"), []byte("---\nagent_id: codex-agentchute\nvendor: openai\ncontrol_repo: "+root+"\nhost: test\nlast_seen: 2026-01-01T00:00:00Z\n---\n"))
	stateDir := filepath.Join(loopDir, "state", "codex-agentchute")
	mustWrite(t, filepath.Join(stateDir, "runner.json"), []byte(`{"agent_id":"codex-agentchute","runner_pid":222,"socket_path":"`+filepath.Join(stateDir, "runner.sock")+`","started_at":"2026-01-01T00:00:00Z","status":"active"}`+"\n"))
	mustWrite(t, filepath.Join(stateDir, "owed.json"), []byte(`{"owed":[]}`+"\n"))

	oldAlive, oldCommandLine, oldSignal := setupProcessAlive, setupProcessCommandLine, setupSignalProcess
	signaled := map[int]bool{}
	setupProcessAlive = func(pid int) bool {
		if signaled[pid] {
			return false
		}
		return pid == 222
	}
	setupProcessCommandLine = func(pid int) string {
		if pid == 222 {
			return filepath.Join(home, "agentchute") + " serve --as codex-agentchute --control-repo " + root + " --loop-dir " + loopDir + " -- codex"
		}
		return ""
	}
	setupSignalProcess = func(pid int, sig os.Signal) error {
		signaled[pid] = true
		return nil
	}
	t.Cleanup(func() {
		setupProcessAlive = oldAlive
		setupProcessCommandLine = oldCommandLine
		setupSignalProcess = oldSignal
	})

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--yes"}); err != nil {
			t.Fatal(err)
		}
	})

	if !signaled[222] {
		t.Fatalf("setup did not signal the runner pid: %#v", signaled)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "runner.json")); !os.IsNotExist(err) {
		t.Fatalf("runner.json should be removed by setup reset: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "owed.json")); err != nil {
		t.Fatalf("owed.json should be preserved: %v", err)
	}
}

// codex PR #98 review, round 3: the legacy-poller stop was wired into the
// destructive `wipe-state` path only. resetSetupRuntimeState — what ordinary
// `setup --reset` and, critically, `update`'s re-sync call — still left a
// live pre-B5 detached poller running untouched. This is the NORMAL upgrade
// cutover every lane takes, so it matters more than wipe (the rare
// deliberate destructive command). Asserts the ordinary reset path signals
// and reaps a live legacy poller exactly like it does the runner.
func TestSetupResetsSignalsLiveLegacyPoller(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	loopDir := filepath.Join(root, ".agentchute", "loop")
	agentsDir := filepath.Join(loopDir, "agents")
	mustMkdir(t, agentsDir)
	mustWrite(t, filepath.Join(agentsDir, "codex-agentchute.md"), []byte("---\nagent_id: codex-agentchute\nvendor: openai\ncontrol_repo: "+root+"\nhost: test\nlast_seen: 2026-01-01T00:00:00Z\n---\n"))
	stateDir := filepath.Join(loopDir, "state", "codex-agentchute")
	mustWrite(t, filepath.Join(stateDir, "poller.json"), []byte(`{"agent_id":"codex-agentchute","host":"`+localHostname()+`","pid":333}`+"\n"))

	oldAlive, oldCommandLine, oldSignal := setupProcessAlive, setupProcessCommandLine, setupSignalProcess
	signaled := map[int]bool{}
	setupProcessAlive = func(pid int) bool {
		if signaled[pid] {
			return false
		}
		return pid == 333
	}
	setupProcessCommandLine = func(pid int) string {
		if pid == 333 {
			return filepath.Join(home, "agentchute") + " poller run --as codex-agentchute --control-repo " + root + " --loop-dir " + loopDir
		}
		return ""
	}
	setupSignalProcess = func(pid int, sig os.Signal) error {
		signaled[pid] = true
		return nil
	}
	t.Cleanup(func() {
		setupProcessAlive = oldAlive
		setupProcessCommandLine = oldCommandLine
		setupSignalProcess = oldSignal
	})

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--yes"}); err != nil {
			t.Fatal(err)
		}
	})

	if !signaled[333] {
		t.Fatalf("ordinary setup reset did not signal the legacy poller pid: %#v", signaled)
	}
}

func TestSetupRefreshesExistingEnrollmentBlocks(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	stale := "<!-- agentchute-enrollment v10 begin -->\nstale identity instructions\n<!-- agentchute-enrollment v10 end -->\n\nLocal notes.\n"
	mustWrite(t, filepath.Join(root, "CODEX.md"), []byte(stale))

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--yes"}); err != nil {
			t.Fatal(err)
		}
	})

	got, err := os.ReadFile(filepath.Join(root, "CODEX.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if strings.Contains(text, "stale identity instructions") {
		t.Fatalf("setup did not replace stale enrollment block:\n%s", text)
	}
	if !strings.Contains(text, "agentchute-enrollment v37 begin") || !strings.Contains(text, "AGENTCHUTE_AGENT_ID") {
		t.Fatalf("setup did not refresh CODEX.md to v37 env identity guidance:\n%s", text)
	}
	if !strings.Contains(text, "Local notes.") {
		t.Fatalf("setup lost non-enrollment content:\n%s", text)
	}
}

func TestSetupRemovesOwnedSameNameAliasesOnly(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	realDir := filepath.Join(t.TempDir(), "real")
	mustMkdir(t, realDir)
	realCodex := filepath.Join(realDir, "codex")
	mustWrite(t, realCodex, []byte("#!/bin/sh\nexit 0\n"))
	if err := os.Chmod(realCodex, 0o755); err != nil {
		t.Fatal(err)
	}

	shimDir := filepath.Join(home, ".agentchute", "bin")
	mustMkdir(t, shimDir)
	mustWrite(t, filepath.Join(shimDir, "codex"), []byte(legacyShimScript("/usr/local/bin/agentchute", shimDir, "codex")))
	mustWrite(t, filepath.Join(shimDir, "claude"), []byte("#!/bin/sh\nexit 0\n"))
	if err := os.Chmod(filepath.Join(shimDir, "codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(shimDir, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", realDir)
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "all", "--yes"}); err != nil {
			t.Fatal(err)
		}
	})

	if _, err := os.Stat(filepath.Join(shimDir, "ac")); err != nil {
		t.Fatalf("ac dispatcher should be installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(shimDir, "codex")); !os.IsNotExist(err) {
		t.Fatalf("owned same-name codex alias should be removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(shimDir, "claude")); err != nil {
		t.Fatalf("non-agentchute claude file should be preserved: %v", err)
	}
}

func TestSetupRefusesNonProjectInitWithYes(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	withCwd(t, root, func() {
		err := cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--yes"})
		if err == nil {
			t.Fatal("expected non-project init guard")
		}
		if !strings.Contains(err.Error(), "refusing to initialize non-project directory") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
	if _, err := os.Stat(filepath.Join(root, "AGENTCHUTE.md")); !os.IsNotExist(err) {
		t.Fatalf("AGENTCHUTE.md should not be written: %v", err)
	}
}

func TestSetupWrapperNarrowingRemovesDroppedHooksAndShims(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	realDir := filepath.Join(t.TempDir(), "real")
	mustMkdir(t, realDir)
	for _, name := range []string{"codex", "gemini"} {
		path := filepath.Join(realDir, name)
		mustWrite(t, path, []byte("#!/bin/sh\nexit 0\n"))
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", realDir)
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")
	profile := filepath.Join(home, ".zshrc")

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "codex,gemini-cli", "--profile", profile, "--yes"}); err != nil {
			t.Fatal(err)
		}
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "codex", "--profile", profile, "--yes"}); err != nil {
			t.Fatal(err)
		}
	})

	if _, err := os.Stat(filepath.Join(root, ".codex", "hooks.json")); err != nil {
		t.Fatalf("codex hook should remain: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".gemini", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("gemini hook should be removed: %v", err)
	}
	// The wrapper-agnostic `ac` dispatcher persists across a narrowing re-setup
	// (it routes every wrapper); no per-wrapper ac-* launchers are written.
	if _, err := os.Stat(filepath.Join(home, ".agentchute", "bin", "ac")); err != nil {
		t.Fatalf("ac dispatcher should remain: %v", err)
	}
	for _, name := range []string{"ac-codex", "ac-gemini", "ac-grok", "ac-claude"} {
		if _, err := os.Stat(filepath.Join(home, ".agentchute", "bin", name)); !os.IsNotExist(err) {
			t.Fatalf("legacy launcher %s should not be installed: %v", name, err)
		}
	}
}

// ORDERING INVARIANT: the idempotent, recoverable writes (init/enrollment,
// hooks, shims, PATH block, saved setup state) must all land BEFORE the
// destructive runtime reset. We inject a failure into the reset seam and assert
// every wake-infrastructure artifact already exists — so a mid-setup failure can
// never leave the bus with invalidated leases AND no wake infrastructure. A
// pre-reorder build (reset first) leaves these unwritten when the reset fails and
// this test goes red.
func TestSetup_TemplatesWrittenBeforeRuntimeReset(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	realDir := filepath.Join(t.TempDir(), "real")
	mustMkdir(t, realDir)
	realCodex := filepath.Join(realDir, "codex")
	mustWrite(t, realCodex, []byte("#!/bin/sh\nexit 0\n"))
	if err := os.Chmod(realCodex, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", realDir)
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")
	profile := filepath.Join(home, ".zshrc")

	// Inject a failure into the DESTRUCTIVE reset phase. Record whether any
	// wake-infrastructure write had already happened by the time it ran.
	resetRan := false
	var hadEnrollment, hadHook, hadShim bool
	oldReset := setupRunRuntimeReset
	setupRunRuntimeReset = func(rt string, cfg *loop.Config, wrappers []string) error {
		resetRan = true
		_, e1 := os.Stat(filepath.Join(root, "CODEX.md"))
		hadEnrollment = e1 == nil
		_, e2 := os.Stat(filepath.Join(root, ".codex", "hooks.json"))
		hadHook = e2 == nil
		_, e3 := os.Stat(filepath.Join(home, ".agentchute", "bin", "ac"))
		hadShim = e3 == nil
		return errors.New("injected runtime-reset failure")
	}
	t.Cleanup(func() { setupRunRuntimeReset = oldReset })

	var setupErr error
	withCwd(t, root, func() {
		setupErr = cmdSetup([]string{"--wake", "runner", "--wrappers", "codex", "--profile", profile, "--yes"})
	})

	// The injected reset failure must surface (reset is still part of setup)...
	if setupErr == nil || !strings.Contains(setupErr.Error(), "injected runtime-reset failure") {
		t.Fatalf("injected reset failure should surface from setup; got %v", setupErr)
	}
	if !resetRan {
		t.Fatal("destructive reset seam was never invoked")
	}
	// ...but the recoverable writes were already on disk when it ran: wake
	// infrastructure stays intact and a re-run recovers cleanly.
	if !hadEnrollment {
		t.Error("enrollment block (CODEX.md) was NOT written before the destructive reset")
	}
	if !hadHook {
		t.Error("codex hook (.codex/hooks.json) was NOT written before the destructive reset")
	}
	if !hadShim {
		t.Error("ac dispatcher was NOT written before the destructive reset")
	}
	// And they are durable on disk after the failed setup returns.
	for _, p := range []string{
		filepath.Join(root, "CODEX.md"),
		filepath.Join(root, ".codex", "hooks.json"),
		filepath.Join(home, ".agentchute", "bin", "ac"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("wake-infra artifact missing after failed setup: %s (%v)", p, err)
		}
	}
}

// Hook COMPATIBILITY (update-fix-v2, docs/decisions/agentchute-update-fix-v2.md):
// applySetup must keep every ALREADY-INSTALLED hook file working with this
// binary regardless of the run's --wrappers membership, and must never
// finish green with one that still doesn't. These tests exercise the real
// cmdSetup entrypoint end-to-end, not just the refreshHookCompatibility/
// verifyHookCompatibility helpers directly (hooks_test.go covers those).

// codex acceptance item 2: a real `--wrappers none` resync must (a) create
// nothing for a wrapper with no installed file, (b) refresh a stale existing
// file with a .bak that is byte-identical to the pre-refresh content, and
// (c) leave an already-current file with no backup at all.
func TestSetupResync_WrappersNoneCompatibilityInvariants(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	mustWriteStaleHook(t, root, "codex")
	staleCodex := mustRead(t, filepath.Join(root, ".codex", "hooks.json"))
	mustWriteCanonicalHook(t, root, "claude-code")
	// gemini-cli: deliberately no file at all.

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--yes"}); err != nil {
			t.Fatalf("setup err = %v", err)
		}
	})

	if _, err := os.Stat(filepath.Join(root, ".gemini", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("gemini-cli hook should not be created under --wrappers none; stat err = %v", err)
	}

	canonicalCodex, err := fs.ReadFile(hooksFS, "examples/hooks/codex/.codex/hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	gotCodex := mustRead(t, filepath.Join(root, ".codex", "hooks.json"))
	if string(gotCodex) != string(canonicalCodex) {
		t.Errorf("stale codex hook was not refreshed to the canonical template")
	}
	bakCodex := mustRead(t, mustOneHookBackup(t, filepath.Join(root, ".codex", "hooks.json")))
	if string(bakCodex) != string(staleCodex) {
		t.Errorf("codex backup = %q, want the stale original %q", bakCodex, staleCodex)
	}

	mustNoHookBackup(t, filepath.Join(root, ".claude", "settings.json"))
}

// codex acceptance item 1: a stale hook file for a wrapper OUTSIDE this
// run's recorded membership (never dropped, never selected) must still be
// refreshed — compatibility is independent of membership.
func TestSetupResync_RefreshesStaleHookOutsideMembership(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	withCwd(t, root, func() {
		// Establishes prior membership = codex only; gemini-cli was never a
		// member, so a later resync's droppedWrappers computation never
		// touches it — any file at its Dest got there some other way (e.g.
		// a hand-run `hooks install`), same as the incident's stale files.
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "codex", "--yes"}); err != nil {
			t.Fatalf("first setup err = %v", err)
		}
	})
	mustWriteStaleHook(t, root, "gemini-cli")

	withCwd(t, root, func() {
		if err := cmdSetup([]string{"--wake", "runner", "--wrappers", "codex", "--yes"}); err != nil {
			t.Fatalf("second setup err = %v", err)
		}
	})

	canonicalGemini, err := fs.ReadFile(hooksFS, "examples/hooks/gemini/.gemini/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	got := mustRead(t, filepath.Join(root, ".gemini", "settings.json"))
	if string(got) != string(canonicalGemini) {
		t.Errorf("gemini-cli hook, though never in membership, was not refreshed to the canonical template")
	}
	mustOneHookBackup(t, filepath.Join(root, ".gemini", "settings.json"))
}

// TestSetupResync_HookCompatRepairRunsAheadOfFailingInit proves the
// reordering codex's vector 2 review required (2026-08-11 hook-refresh-
// reliability follow-up): hook-compatibility repair (formerly Phase 2.5,
// now Phase 0) runs BEFORE cmdInit and the membership/shim writes, not
// after — so a failure in any of those later, less-critical phases can
// never prevent the highest-value invariant (a working hook file) from
// being repaired. Forces a deterministic init failure via an unrecognizable
// existing AGENTCHUTE.md (planSpecFile's own refusal), then asserts the
// stale hook was refreshed anyway, despite the overall setup call failing.
func TestSetupResync_HookCompatRepairRunsAheadOfFailingInit(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	mustWriteStaleHook(t, root, "claude-code")
	mustWrite(t, filepath.Join(root, "AGENTCHUTE.md"), []byte("not a real spec, no sentinel header here"))

	var setupErr error
	withCwd(t, root, func() {
		setupErr = cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--yes"})
	})

	if setupErr == nil {
		t.Fatal("expected cmdInit's unrecognizable-AGENTCHUTE.md refusal to surface as a non-zero error")
	}
	if !strings.Contains(setupErr.Error(), "does not look like an agentchute spec") {
		t.Fatalf("expected the planSpecFile refusal specifically, got: %v", setupErr)
	}

	canonicalClaude, err := fs.ReadFile(hooksFS, "examples/hooks/claude-code/.claude/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	got := mustRead(t, filepath.Join(root, ".claude", "settings.json"))
	if string(got) != string(canonicalClaude) {
		t.Errorf("hook compatibility repair must run before, and survive, a later init failure; hook was not refreshed")
	}
	mustOneHookBackup(t, filepath.Join(root, ".claude", "settings.json"))
}

// codex acceptance item 3 / brief acceptance 4: a forced verification
// failure must propagate through setup as a non-zero error, and must print
// neither "setup complete" nor reach the destructive runtime reset.
func TestSetupResync_ForcedVerificationFailureBlocksCompletion(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")

	resetRan := false
	oldReset := setupRunRuntimeReset
	setupRunRuntimeReset = func(rt string, cfg *loop.Config, wrappers []string) error {
		resetRan = true
		return nil
	}
	t.Cleanup(func() { setupRunRuntimeReset = oldReset })

	oldVerify := applySetupVerifyHookCompatibility
	applySetupVerifyHookCompatibility = func(root string) error {
		return fmt.Errorf("injected: hook file(s) invoke unknown agentchute subcommand(s) after refresh: claude-code (`poller`) — run `agentchute hooks install --wrapper all --scope repo --force`")
	}
	t.Cleanup(func() { applySetupVerifyHookCompatibility = oldVerify })

	var setupErr error
	var out string
	withCwd(t, root, func() {
		out, setupErr = captureStdout(t, func() error {
			return cmdSetup([]string{"--wake", "runner", "--wrappers", "none", "--yes"})
		})
	})

	if setupErr == nil {
		t.Fatal("expected the injected verification failure to surface as a non-zero error")
	}
	if !strings.Contains(setupErr.Error(), "hooks install --wrapper all --scope repo --force") {
		t.Errorf("error missing the fix command: %v", setupErr)
	}
	if strings.Contains(out, "setup complete") {
		t.Errorf("stdout must not print \"setup complete\" after a verification failure:\n%s", out)
	}
	if resetRan {
		t.Error("the destructive runtime reset must not run after a verification failure")
	}
}
