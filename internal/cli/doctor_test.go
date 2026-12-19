package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentchute/agentchute/internal/loop"
)

// findCheck returns the named check from a report, or fails the test.
func findCheck(t *testing.T, r doctorReport, name string) doctorCheck {
	t.Helper()
	for _, c := range r.Checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("check %q not in report; checks=%v", name, r.Checks)
	return doctorCheck{}
}

func newDoctorCfg(t *testing.T) *loop.Config {
	t.Helper()
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	root := t.TempDir()
	cfg := &loop.Config{
		ControlRepo: root,
		LoopDir:     filepath.Join(root, ".agentchute", "loop"),
		Vendor:      "agentchute",
	}
	// Scaffold the same layout init produces.
	for _, d := range []string{cfg.AgentsDir(), filepath.Join(cfg.LoopDir, "inbox")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return cfg
}

func TestDoctorMissingScaffoldBlocks(t *testing.T) {
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	root := t.TempDir()
	cfg := &loop.Config{
		ControlRepo: root,
		LoopDir:     filepath.Join(root, ".agentchute", "loop"),
		Vendor:      "agentchute",
	}
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "loop_dir_scaffold")
	if got.Severity != severityBlocker {
		t.Errorf("loop_dir_scaffold severity = %q, want BLOCKER", got.Severity)
	}
	if r.Blockers == 0 {
		t.Errorf("Blockers = 0; want >0 (missing scaffold)")
	}
}

// v2.5 plan B5: the `live` dir scan was removed from findStaleTempFiles along
// with live.go — a stale temp file under it is no longer a directory that
// exists, let alone one this check walks.
func TestDoctorWarnsOnStaleTempFiles(t *testing.T) {
	cfg := newDoctorCfg(t)
	now := time.Date(2026, 7, 2, 0, 0, 0, 0, time.UTC)
	inboxDir := cfg.AgentInboxDir("codex")
	stateDir := cfg.AgentStateDir("codex")
	for _, dir := range []string{inboxDir, stateDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	staleInbox := filepath.Join(inboxDir, ".tmp_inbox")
	staleState := filepath.Join(stateDir, ".tmp_lease")
	staleAgent := filepath.Join(cfg.AgentsDir(), ".tmp_codex.md_123")
	freshInbox := filepath.Join(inboxDir, ".tmp_fresh")
	normalState := filepath.Join(stateDir, "serve.claim")
	for _, path := range []string{staleInbox, staleState, staleAgent, freshInbox, normalState} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	staleTime := now.Add(-2 * time.Hour)
	freshTime := now.Add(-30 * time.Minute)
	for _, path := range []string{staleInbox, staleState, staleAgent} {
		if err := os.Chtimes(path, staleTime, staleTime); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(freshInbox, freshTime, freshTime); err != nil {
		t.Fatal(err)
	}

	r := runDoctorChecks(cfg, "", doctorOptions{Now: now})
	got := findCheck(t, r, "stale_temp_files")
	if got.Severity != severityWarn {
		t.Fatalf("stale_temp_files severity = %q, want WARN; message=%q", got.Severity, got.Message)
	}
	for _, want := range []string{
		"3 stale .tmp_* file(s)",
		".agentchute/loop/agents/.tmp_codex.md_123",
		".agentchute/loop/inbox/codex/.tmp_inbox",
		".agentchute/loop/state/codex/.tmp_lease",
	} {
		if !strings.Contains(got.Message, want) {
			t.Fatalf("stale_temp_files message missing %q:\n%s", want, got.Message)
		}
	}
	if strings.Contains(got.Message, ".tmp_fresh") || strings.Contains(got.Message, "serve.claim") {
		t.Fatalf("stale_temp_files reported non-stale/non-temp file:\n%s", got.Message)
	}
}

func TestDoctorSpecFreshnessMatchesEmbeddedSpec(t *testing.T) {
	cfg := newDoctorCfg(t)
	if err := os.WriteFile(filepath.Join(cfg.ControlRepo, "AGENTCHUTE.md"), []byte(embeddedSpecContent), 0o644); err != nil {
		t.Fatal(err)
	}

	got := checkSpecFreshness(cfg)
	if got.Severity != severityOK {
		t.Fatalf("spec_freshness severity = %q, want OK; message=%q", got.Severity, got.Message)
	}
	if !strings.Contains(got.Message, "matches embedded spec") {
		t.Fatalf("spec_freshness message missing match text: %q", got.Message)
	}
}

// TestDoctorSpecFreshnessWarnsOnStaleSpec: 2026-08-11 hook-refresh-
// reliability follow-up, finding 3. planSpecFile now actually refreshes a
// stale AGENTCHUTE.md on resync (init.go's version-compare-and-replace, no
// longer skip-if-present), so the remediation text must say so instead of
// the old, actively wrong "update the binary instead" framing that never
// fixed anything.
func TestDoctorSpecFreshnessWarnsOnStaleSpec(t *testing.T) {
	cfg := newDoctorCfg(t)
	if err := os.WriteFile(filepath.Join(cfg.ControlRepo, "AGENTCHUTE.md"), []byte("# AGENTCHUTE.md\n<!-- agentchute-spec v1 -->\n\nold specification\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := checkSpecFreshness(cfg)
	if got.Severity != severityWarn {
		t.Fatalf("spec_freshness severity = %q, want WARN; message=%q", got.Severity, got.Message)
	}
	for _, want := range []string{"differs from this binary's embedded spec", "disk sha256=", "embedded sha256=", "stale", "agentchute setup", "agentchute update", "automatically"} {
		if !strings.Contains(got.Message, want) {
			t.Fatalf("spec_freshness message missing %q: %q", want, got.Message)
		}
	}
	if strings.Contains(got.Message, "agentchute init") {
		t.Fatalf("spec_freshness message must not recommend `agentchute init`, which never touches an existing recognizable spec: %q", got.Message)
	}
}

// TestDoctorSpecFreshnessNewerVersionLeftAlone: a disk copy marked newer
// than this binary's embedded spec version is the one case planSpecFile
// deliberately leaves untouched — doctor's message must say so, not claim
// it is stale and about to be auto-fixed.
func TestDoctorSpecFreshnessNewerVersionLeftAlone(t *testing.T) {
	cfg := newDoctorCfg(t)
	future := fmt.Sprintf("# AGENTCHUTE.md\n<!-- agentchute-spec v%d -->\n\nfrom-the-future copy\n", specVersion+1)
	if err := os.WriteFile(filepath.Join(cfg.ControlRepo, "AGENTCHUTE.md"), []byte(future), 0o644); err != nil {
		t.Fatal(err)
	}

	got := checkSpecFreshness(cfg)
	if got.Severity != severityWarn {
		t.Fatalf("spec_freshness severity = %q, want WARN; message=%q", got.Severity, got.Message)
	}
	for _, want := range []string{"newer than this binary", "left alone on purpose"} {
		if !strings.Contains(got.Message, want) {
			t.Fatalf("spec_freshness message missing %q: %q", want, got.Message)
		}
	}
	if strings.Contains(got.Message, "stale") {
		t.Fatalf("spec_freshness message must not call a deliberately newer spec stale: %q", got.Message)
	}
}

func TestDoctorSpecFreshnessSkipsWhenEmbeddedSpecUnavailable(t *testing.T) {
	cfg := newDoctorCfg(t)
	if err := os.WriteFile(filepath.Join(cfg.ControlRepo, "AGENTCHUTE.md"), []byte("# AGENTCHUTE.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prev := embeddedSpecContent
	embeddedSpecContent = ""
	t.Cleanup(func() { embeddedSpecContent = prev })

	got := checkSpecFreshness(cfg)
	if got.Severity != severitySkip {
		t.Fatalf("spec_freshness severity = %q, want SKIP; message=%q", got.Severity, got.Message)
	}
}

func TestDoctorBareAgentchuteCheckInHookBlocks(t *testing.T) {
	cfg := newDoctorCfg(t)
	// Drop a hook file that contains the silent-drain antipattern.
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookContent := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"agentchute check --as claude-code"}]}]}}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_content_sanity")
	if got.Severity != severityBlocker {
		t.Errorf("hook_content_sanity severity = %q, want BLOCKER (bare `agentchute check` in hook)", got.Severity)
	}
	if !strings.Contains(got.Message, "claude-code") {
		t.Errorf("message should name claude-code wrapper: %q", got.Message)
	}
}

// Codex review on bff226c: the templated `check` form must also be
// caught. The silent-drain risk doesn't depend on the binary resolution
// path; check archives regardless of how it was invoked.
func TestDoctorTemplatedAgentchuteCheckInHookBlocks(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookContent := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"${AGENTCHUTE_BIN:-agentchute} check --as claude-code"}]}]}}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_content_sanity")
	if got.Severity != severityBlocker {
		t.Errorf("hook_content_sanity severity = %q, want BLOCKER for templated `${AGENTCHUTE_BIN:-agentchute} check`", got.Severity)
	}
}

func TestDoctorEnvOnlyAgentchuteCheckInHookBlocks(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookContent := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"$AGENTCHUTE_BIN check --as claude-code"}]}]}}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_content_sanity")
	if got.Severity != severityBlocker {
		t.Errorf("hook_content_sanity severity = %q, want BLOCKER for env-only `$AGENTCHUTE_BIN check`", got.Severity)
	}
}

// Codex review on bff226c: a mixed file with a templated `pending` and a
// bare `agentchute check` must be flagged for the bare-check, not given a
// pass because some other command uses the override convention.
func TestDoctorMixedFormsDoNotMaskCheckOffender(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookContent := `{"hooks":{
		"SessionStart":[{"hooks":[{"type":"command","command":"${AGENTCHUTE_BIN:-agentchute} boot --as claude-code --vendor anthropic"}]}],
		"UserPromptSubmit":[{"hooks":[{"type":"command","command":"agentchute check --as claude-code"}]}]
	}}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_content_sanity")
	if got.Severity != severityBlocker {
		t.Errorf("hook_content_sanity severity = %q, want BLOCKER (mixed bare-check + templated must still flag the bare-check)", got.Severity)
	}
}

// Bug found on #74: a `permissions.allow` entry that merely *names* an
// agentchute subcommand (e.g. "Bash(agentchute check:*)") is not a hook
// invoking that subcommand. checkHookContentSanity must scan only actual
// hook command strings, not the raw file body, or a permissions allowlist
// naming `agentchute check` (a legitimate, recommended config) trips a
// false BLOCKER in both `doctor` and CI.
func TestDoctorPermissionsAllowNamingCheckDoesNotBlock(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Templated command form + AGENTCHUTE_BIN stub, so this test exercises
	// only the hook_content_sanity fix and not incidental PATH resolution
	// (same pattern as TestDoctorWarnsOnUnreadInboxNotBlocks).
	stub := filepath.Join(cfg.ControlRepo, "stub-agentchute")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", stub)
	hookContent := `{
		"permissions": {"allow": ["Bash(agentchute check:*)", "Bash(agentchute send:*)"]},
		"hooks": {"UserPromptSubmit":[{"hooks":[{"type":"command","command":"${AGENTCHUTE_BIN:-agentchute} pending --as claude-code"}]}]}
	}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	got := checkHookContentSanity(cfg)
	if got.Severity != severityOK {
		t.Errorf("hook_content_sanity severity = %q, want OK (permissions.allow naming `agentchute check` is not a hook invoking it); msg=%q", got.Severity, got.Message)
	}
}

// Sonnet review on 38733e1: a malformed hook JSON must not fall back to
// raw-body scanning, or the same false-positive re-opens gated behind a
// parse error (a permissions substring naming `agentchute check` inside a
// syntactically broken file would still match on the raw body). Invalid
// JSON gets its own WARN signal instead of ever running the command
// regexes over unparsed content.
func TestDoctorMalformedHookJSONWithPermissionsSubstringDoesNotBlock(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Syntactically invalid (trailing comma, unclosed object) but still
	// contains the literal substring "agentchute check" via the
	// permissions entry — exactly the shape that would false-positive if
	// hookCommandBody's parse-error path fell back to raw-body scanning.
	malformed := `{
		"permissions": {"allow": ["Bash(agentchute check:*)",]},
		"hooks": {"UserPromptSubmit":[{"hooks":[{"type":"command","command":"agentchute pending --as claude-code"}]}]}
	`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(malformed), 0o644); err != nil {
		t.Fatal(err)
	}
	got := checkHookContentSanity(cfg)
	if got.Severity != severityWarn {
		t.Errorf("hook_content_sanity severity = %q, want WARN (invalid JSON, not a BLOCKER, and must not scan raw body); msg=%q", got.Severity, got.Message)
	}
}

// TestDoctorCanonicalInstalledTemplatesPassHookContentSanity is codex review
// PR #89 finding #5 (the A8 plan's explicit acceptance criterion): install
// the REAL, embedded hook templates for all three hook-capable wrappers —
// the exact bytes `hooks install` ships, now carrying the new
// PreToolUse/BeforeTool guard entries and the collapsed turn-end Stop/
// BeforeAgent entries — and prove `doctor`'s hook_content_sanity check stays
// green against them. This is the regression class PR #74 shipped (an
// embedded hook edit that silently tripped doctor's own sanity check);
// synthetic hand-built fixtures in the tests above cannot catch a mistake in
// the actual shipped templates.
func TestDoctorCanonicalInstalledTemplatesPassHookContentSanity(t *testing.T) {
	cfg := newDoctorCfg(t)
	// `hooks install` discovers its own control repo from cwd (it does not
	// accept a *loop.Config directly), which requires the AGENTCHUTE.md
	// marker newDoctorCfg's bare scaffold doesn't write.
	mustWrite(t, filepath.Join(cfg.ControlRepo, "AGENTCHUTE.md"), []byte("# Spec"))
	withCwd(t, cfg.ControlRepo, func() {
		if _, err := captureStdout(t, func() error {
			return cmdHooks([]string{"install", "--wrapper", "all"})
		}); err != nil {
			t.Fatalf("hooks install --wrapper all: %v", err)
		}
	})
	// hook_content_sanity ALSO checks that every templated
	// `${AGENTCHUTE_BIN:-agentchute}` reference actually resolves (dev
	// machines have `agentchute`/`ac` on PATH from local builds, but a clean
	// CI runner does not — codex review, PR #89: this test passed locally by
	// accident and failed both CI jobs deterministically). Point
	// AGENTCHUTE_BIN at a stub and put it on PATH for Muse's portable bare
	// command, so neither template form depends on a developer install.
	stub := filepath.Join(cfg.ControlRepo, "agentchute")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", stub)
	t.Setenv("PATH", cfg.ControlRepo+string(os.PathListSeparator)+os.Getenv("PATH"))

	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_content_sanity")
	if got.Severity != severityOK {
		t.Fatalf("hook_content_sanity severity = %q, want OK against the canonical installed templates; msg=%q", got.Severity, got.Message)
	}
	if r.Blockers != 0 {
		t.Errorf("Blockers = %d, want 0 against the canonical installed templates", r.Blockers)
	}
}

// The v1.5.0 cutover outage class (docs/decisions/
// agentchute-v150-cutover-incident-and-fix.md): a hook template written by an
// older binary invokes a subcommand the current binary removed (`poller
// ensure`), every hook invocation dies with `unknown command`, and
// UserPromptSubmit failures block prompts fleet-wide. doctor must name the
// stale token instead of reporting the hooks clean.
func TestDoctorUnknownHookSubcmdBlocks(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// AGENTCHUTE_BIN stub so the resolution check can't be the blocker that
	// trips — this test must prove the unknown-subcommand branch fires.
	stub := filepath.Join(cfg.ControlRepo, "stub-agentchute")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", stub)
	hookContent := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"${AGENTCHUTE_BIN:-agentchute} poller ensure --vendor anthropic --quiet"}]}]}}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_content_sanity")
	if got.Severity != severityBlocker {
		t.Fatalf("hook_content_sanity severity = %q, want BLOCKER (hook invokes removed subcommand `poller`); msg=%q", got.Severity, got.Message)
	}
	for _, want := range []string{"poller", "hooks install --wrapper all --scope repo --force"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("message %q missing %q", got.Message, want)
		}
	}
	if r.Blockers == 0 {
		t.Errorf("Blockers = 0; want >0 (unknown hook subcommand)")
	}
}

// Hyphenated registered subcommands (`turn-end`, `self-check`) must pass the
// token extraction — a token regex that stops at `-` would misread
// `turn-end` as unknown token `turn`.
func TestDoctorHyphenatedKnownSubcmdsPass(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(cfg.ControlRepo, "stub-agentchute")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", stub)
	hookContent := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"${AGENTCHUTE_BIN:-agentchute} turn-end --json"},{"type":"command","command":"${AGENTCHUTE_BIN:-agentchute} self-check --quiet"}]}]}}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_content_sanity")
	if got.Severity != severityOK {
		t.Fatalf("hook_content_sanity severity = %q, want OK for hyphenated registered subcommands; msg=%q", got.Severity, got.Message)
	}
}

// Same guard the `check` rule needed on #74: a permissions.allow entry that
// merely names an unknown subcommand is not a hook invoking it. The
// unknown-subcommand scan must consume hookCommandBody output only.
func TestDoctorUnknownSubcmdInPermissionsOnlyPasses(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(cfg.ControlRepo, "stub-agentchute")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", stub)
	hookContent := `{
		"permissions": {"allow": ["Bash(agentchute poller:*)"]},
		"hooks": {"SessionStart":[{"hooks":[{"type":"command","command":"${AGENTCHUTE_BIN:-agentchute} boot --context-only"}]}]}
	}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	got := checkHookContentSanity(cfg)
	if got.Severity != severityOK {
		t.Fatalf("hook_content_sanity severity = %q, want OK (permissions-only mention of an unknown subcommand); msg=%q", got.Severity, got.Message)
	}
}

// Codex review on bff226c: --json discovery failure must still exit
// errBlocked. Previously emitDoctorJSON returned nil before the
// errBlocked guard ran.
func TestCmdDoctorJSONDiscoveryFailureBlocks(t *testing.T) {
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	root := t.TempDir()
	withCwd(t, root, func() {
		_, err := captureStdout(t, func() error { return cmdDoctor([]string{"--json"}) })
		if err == nil {
			t.Fatal("expected error on missing scaffold with --json")
		}
		if !errors.Is(err, errBlocked) {
			t.Errorf("err = %v, want errBlocked", err)
		}
	})
}

// The templated form ${AGENTCHUTE_BIN:-agentchute} passes sanity when
// AGENTCHUTE_BIN points at a valid binary (the documented override path).
// Updated post-codex review (bff226c): the templated form is no longer a
// free pass; it specifically requires AGENTCHUTE_BIN OR PATH to resolve.
func TestDoctorTemplatedBinaryReferenceIsOKWhenAGENTCHUTE_BINSet(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookContent := `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[{"type":"command","command":"${AGENTCHUTE_BIN:-agentchute} boot --as claude-code --vendor anthropic --context-only"}]}]}}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	// Create a stub "binary" the env var can point at — only its existence
	// matters for the resolution check.
	stub := filepath.Join(cfg.ControlRepo, "stub-agentchute")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", stub)
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_content_sanity")
	if got.Severity != severityOK {
		t.Errorf("hook_content_sanity severity = %q, want OK (templated form resolves via AGENTCHUTE_BIN)", got.Severity)
	}
}

// Conversely: templated form with NO AGENTCHUTE_BIN AND no PATH resolution
// is now a BLOCKER (codex review on bff226c — the previous lax pass was
// a real gap).
func TestDoctorTemplatedBinaryReferenceBlocksWhenNothingResolves(t *testing.T) {
	cfg := newDoctorCfg(t)
	claudeDir := filepath.Join(cfg.ControlRepo, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookContent := `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[{"type":"command","command":"${AGENTCHUTE_BIN:-agentchute} boot --as claude-code --vendor anthropic"}]}]}}`
	if err := os.WriteFile(filepath.Join(claudeDir, "settings.json"), []byte(hookContent), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", "")
	// Note: test runner's PATH may or may not have `agentchute`. The
	// reliable check is to set AGENTCHUTE_BIN to "" — which makes the
	// templated form depend entirely on PATH — and assert at least that
	// the severity is NOT OK if PATH also lacks the binary. Skip if
	// PATH happens to have it (e.g., developer ran the test from a
	// shell with agentchute installed).
	if isAgentchuteOnPath() {
		t.Skip("agentchute is on PATH in this test environment; cannot test the BLOCKER path")
	}
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_content_sanity")
	if got.Severity != severityBlocker {
		t.Errorf("hook_content_sanity severity = %q, want BLOCKER (no AGENTCHUTE_BIN, no PATH)", got.Severity)
	}
}

func TestDoctorMissingInboxCitesEnrollment(t *testing.T) {
	got := checkInboxState(newDoctorCfg(t), "codex")
	if got.Severity != severityBlocker || !strings.Contains(got.Message, "AgentChute reference §5.3 Enforced enrollment") {
		t.Errorf("missing inbox should block and cite the enrollment rule, got %+v", got)
	}
}

func TestDoctorPerAgentChecksRunWithAgentID(t *testing.T) {
	cfg := newDoctorCfg(t)
	// Write a valid registration so the per-agent checks have something
	// to act on.
	regPath := cfg.AgentRegistrationPath("claude-code")
	reg := &loop.Registration{
		AgentID:     "claude-code",
		Vendor:      "anthropic",
		ControlRepo: cfg.ControlRepo,
		Host:        "doctor-test",
		LastSeen:    time.Now().UTC().Truncate(time.Second),
	}
	if err := loop.WriteRegistration(regPath, reg); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.AgentInboxDir("claude-code"), 0o700); err != nil {
		t.Fatal(err)
	}

	r := runDoctorChecks(cfg, "claude-code", doctorOptions{Now: time.Now().UTC()})

	for _, name := range []string{"self_registration", "registration_freshness", "inbox_state"} {
		c := findCheck(t, r, name)
		if c.Severity == "" {
			t.Errorf("%s has empty severity", name)
		}
	}

	// Self registration must be OK.
	if got := findCheck(t, r, "self_registration"); got.Severity != severityOK {
		t.Errorf("self_registration severity = %q, want OK", got.Severity)
	}
	// Gate 6a (pull-only): wake_target_validity / runner_socket_staleness checks
	// were removed (sender-side wake reachability no longer exists).
}

func TestDoctorProtocolVersionAbsentIsSilent(t *testing.T) {
	cfg := newDoctorCfg(t)
	now := time.Now().UTC().Truncate(time.Second)
	for _, reg := range []*loop.Registration{
		{
			AgentID:         "codex",
			ProtocolVersion: loop.CurrentProtocolVersion,
			Vendor:          "openai",
			ControlRepo:     cfg.ControlRepo,
			Host:            "doctor-test",
			LastSeen:        now,
		},
		{
			AgentID:     "gemini-cli",
			Vendor:      "google",
			ControlRepo: cfg.ControlRepo,
			Host:        "doctor-test",
			LastSeen:    now,
		},
	} {
		if err := loop.WriteRegistration(cfg.AgentRegistrationPath(reg.AgentID), reg); err != nil {
			t.Fatal(err)
		}
	}

	got := checkProtocolVersions(cfg)
	if got.Severity != severityOK {
		t.Fatalf("protocol_version severity = %q, want OK; msg=%q", got.Severity, got.Message)
	}
	if strings.Contains(got.Message, "gemini-cli") {
		t.Fatalf("absent-v legacy registration must not warn: %q", got.Message)
	}
}

func TestDoctorProtocolVersionMismatchWarns(t *testing.T) {
	cfg := newDoctorCfg(t)
	reg := &loop.Registration{
		AgentID:         "future",
		ProtocolVersion: loop.CurrentProtocolVersion + 1,
		Vendor:          "test",
		ControlRepo:     cfg.ControlRepo,
		Host:            "doctor-test",
		LastSeen:        time.Now().UTC().Truncate(time.Second),
	}
	if err := loop.WriteRegistration(cfg.AgentRegistrationPath(reg.AgentID), reg); err != nil {
		t.Fatal(err)
	}

	got := checkProtocolVersions(cfg)
	if got.Severity != severityWarn {
		t.Fatalf("protocol_version severity = %q, want WARN; msg=%q", got.Severity, got.Message)
	}
	if !strings.Contains(got.Message, "future reports protocol v4; expected v2.5 — update and restart every lane before resuming sends") {
		t.Fatalf("protocol_version warning missing mismatch detail: %q", got.Message)
	}
}

// Gate 6a (pull-only): TestDoctorTmuxWakeValidityHonorsProbeSeam was removed
// along with the checkWakeTargetValidity tmux arm it exercised.

func TestDoctorAsBlocksWhenActingWrapperHookMissing(t *testing.T) {
	cfg := newDoctorCfg(t)
	for _, dir := range []string{".claude", ".gemini"} {
		if err := os.MkdirAll(filepath.Join(cfg.ControlRepo, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(cfg.ControlRepo, ".claude", "settings.json"), []byte(`{"hooks":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.ControlRepo, ".gemini", "settings.json"), []byte(`{"hooks":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	r := runDoctorChecks(cfg, "codex", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_file_presence")
	if got.Severity != severityBlocker {
		t.Fatalf("hook_file_presence severity = %q, want BLOCKER when codex hook is missing", got.Severity)
	}
	if !strings.Contains(got.Message, "hooks install --wrapper codex") {
		t.Fatalf("message missing codex install hint: %q", got.Message)
	}
}

// Run the printed shell command with a harmless stand-in for agentchute.
// Both the working directory and the runner's pins point at a different repo.
func TestDoctorHookRepairTargetsInspectedProject(t *testing.T) {
	other := hooksRepoFixture(t)
	root := filepath.Join(t.TempDir(), "Alex's project $HOME")
	cfg := &loop.Config{ControlRepo: root, LoopDir: filepath.Join(root, ".custom", "loop")}
	mustMkdir(t, cfg.LoopDir)
	bin := t.TempDir()
	stub := filepath.Join(bin, "agentchute")
	mustWrite(t, stub, []byte("#!/bin/sh\nprintf '%s\\n' \"$AGENTCHUTE_CONTROL_REPO\" \"$AGENTCHUTE_LOOP_DIR\" \"$*\"\n"))
	if err := os.Chmod(stub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_CONTROL_REPO", other)
	t.Setenv("AGENTCHUTE_LOOP_DIR", filepath.Join(other, ".agentchute", "loop"))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	verify := func(check doctorCheck, flags string) {
		t.Helper()
		_, hint, ok := strings.Cut(check.Message, "`env ")
		if !ok {
			t.Fatalf("missing pinned repair in %q", check.Message)
		}
		command, _, _ := strings.Cut(hint, "`")
		cmd := exec.Command("/bin/sh", "-c", "env "+command)
		cmd.Dir = other
		out, err := cmd.CombinedOutput()
		if err != nil || string(out) != root+"\n"+cfg.LoopDir+"\nhooks install "+flags+"\n" {
			t.Fatalf("repair %q: %v, got %q", command, err, out)
		}
	}
	verify(checkHookFilePresence(cfg, "codex", doctorOptions{}), "--wrapper codex")
	mustMkdir(t, filepath.Join(root, ".codex"))
	mustWrite(t, filepath.Join(root, ".codex", "hooks.json"), []byte(`{"hooks":{"Stop":[{"hooks":[{"command":"agentchute poller ensure"}]}]}}`))
	verify(checkHookFilePresence(cfg, "codex", doctorOptions{}), "--wrapper all --scope repo --force")
	verify(checkHookContentSanity(cfg), "--wrapper all --scope repo --force")
}

func TestDoctorAsBlocksWhenActingWrapperHookDiverged(t *testing.T) {
	cfg := newDoctorCfg(t)
	if err := os.MkdirAll(filepath.Join(cfg.ControlRepo, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.ControlRepo, ".codex", "hooks.json"), []byte(`{"hooks":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	r := runDoctorChecks(cfg, "codex", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_file_presence")
	if got.Severity != severityBlocker {
		t.Fatalf("hook_file_presence severity = %q, want BLOCKER when codex hook diverged", got.Severity)
	}
	if !strings.Contains(got.Message, "--force") {
		t.Fatalf("message missing force reinstall hint: %q", got.Message)
	}
}

func TestDoctorAsBlocksWhenNonActingInstalledHookDiverged(t *testing.T) {
	cfg := newDoctorCfg(t)
	mustWriteCanonicalHook(t, cfg.ControlRepo, "codex")
	mustWriteCanonicalHook(t, cfg.ControlRepo, "claude-code")

	path := filepath.Join(cfg.ControlRepo, ".claude", "settings.json")
	canonical := string(mustRead(t, path))
	diverged := strings.Replace(canonical, "turn-end --json", "gate --before finish --json", 1)
	if diverged == canonical {
		t.Fatal("canonical claude-code hook did not contain the expected turn-end command")
	}
	mustWrite(t, path, []byte(diverged))

	r := runDoctorChecks(cfg, "codex", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "hook_file_presence")
	if got.Severity != severityBlocker {
		t.Fatalf("hook_file_presence severity = %q, want BLOCKER for non-acting claude-code drift; msg=%q", got.Severity, got.Message)
	}
	if !strings.Contains(got.Message, "claude-code") || !strings.Contains(got.Message, "--force") {
		t.Fatalf("message should name claude-code and the forced repair: %q", got.Message)
	}
}

// A tmux/herdr-only wake set — including the combined "tmux,herdr" — installs
// only hookless shims, so a hookable wrapper (codex) relies on its lifecycle
// hook and shadowing is not applicable. Regression for the pre-fix `wake ==
// tmux || wake == herdr` equality, which failed any multi-token set and emitted
// false shadowing WARNs.
// The v0.8.8 ac_dispatcher check: OK when the `ac` dispatcher resolves from the
// shim dir ahead of any other `ac` (e.g. the system /usr/sbin/ac), WARN when a
// non-shim-dir `ac` shadows it or the shim dir is absent from PATH.
func TestDoctorAcDispatcherResolution(t *testing.T) {
	cfg := newDoctorCfg(t)
	shimDir := filepath.Join(t.TempDir(), "shim")
	sysDir := filepath.Join(t.TempDir(), "sbin") // stand-in for /usr/sbin
	for _, d := range []string{shimDir, sysDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExec := func(path string) {
		mustWrite(t, path, []byte("#!/bin/sh\nexit 0\n"))
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExec(filepath.Join(shimDir, "ac"))
	writeExec(filepath.Join(sysDir, "ac"))

	gs := &setupGlobalState{Wake: "runner", ShimDir: shimDir}
	mkOpts := func(pathEnv string) doctorOptions {
		return doctorOptions{GlobalState: gs, PoolState: &setupPoolState{Wake: "runner"}, PathEnv: pathEnv}
	}
	sep := string(os.PathListSeparator)

	// OK: shim dir precedes the system ac.
	got := checkWrapperShadowing(cfg, "codex", mkOpts(shimDir+sep+sysDir))
	if got.Name != "ac_dispatcher" || got.Severity != severityOK {
		t.Fatalf("precedes case: name=%q sev=%q msg=%q, want ac_dispatcher OK", got.Name, got.Severity, got.Message)
	}

	// WARN: the system ac precedes the shim dir (shadowing).
	got = checkWrapperShadowing(cfg, "codex", mkOpts(sysDir+sep+shimDir))
	if got.Severity != severityWarn || !strings.Contains(got.Message, "shadows the agentchute dispatcher") {
		t.Fatalf("shadowed case: sev=%q msg=%q, want WARN shadowing", got.Severity, got.Message)
	}

	// WARN: shim dir not on PATH.
	got = checkWrapperShadowing(cfg, "codex", mkOpts(sysDir))
	if got.Severity != severityWarn || !strings.Contains(got.Message, "not on PATH") {
		t.Fatalf("not-on-path case: sev=%q msg=%q, want WARN not-on-PATH", got.Severity, got.Message)
	}
}

func TestDoctorBlocksOnBinaryVersionMismatch(t *testing.T) {
	cfg := newDoctorCfg(t)
	root := t.TempDir()
	shimDir := filepath.Join(root, "shim")
	pathDir := filepath.Join(root, "path")
	runningBin := filepath.Join(root, "running-agentchute")
	dispatcherBin := filepath.Join(root, "dispatcher-agentchute")
	pathBin := filepath.Join(pathDir, "agentchute")

	for _, path := range []string{runningBin, dispatcherBin, pathBin} {
		mustWrite(t, path, []byte("binary fixture"))
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(t, filepath.Join(shimDir, "ac"), []byte(renderDispatcherScript(dispatcherBin, shimDir)))

	readVersion := func(path string) (string, error) {
		switch {
		case samePath(path, runningBin), samePath(path, dispatcherBin):
			return "1.5.3", nil
		case samePath(path, pathBin):
			return "1.0.0", nil
		default:
			return "", os.ErrNotExist
		}
	}
	r := runDoctorChecks(cfg, "", doctorOptions{
		Now:               time.Now().UTC(),
		PathEnv:           pathDir,
		GlobalState:       &setupGlobalState{Wake: "runner", ShimDir: shimDir},
		PoolState:         &setupPoolState{Wake: "runner"},
		RunningExecutable: runningBin,
		RunningVersion:    "1.5.3",
		ReadBinaryVersion: readVersion,
	})
	got := findCheck(t, r, "binary_identity")
	if got.Severity != severityBlocker {
		t.Fatalf("binary_identity severity = %q, want BLOCKER; msg=%q", got.Severity, got.Message)
	}
	for _, want := range []string{"running=1.5.3", "dispatcher=1.5.3", "PATH=1.0.0"} {
		if !strings.Contains(got.Message, want) {
			t.Fatalf("binary_identity message missing %q: %q", want, got.Message)
		}
	}
}

func TestDoctorBinaryVersionsAgree(t *testing.T) {
	root := t.TempDir()
	shimDir := filepath.Join(root, "shim")
	runningBin := filepath.Join(root, "agentchute")
	mustWrite(t, runningBin, []byte("binary fixture"))
	if err := os.Chmod(runningBin, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(shimDir, "ac"), []byte(renderDispatcherScript(runningBin, shimDir)))

	got := checkBinaryIdentity(doctorOptions{
		PathEnv:           root,
		GlobalState:       &setupGlobalState{Wake: "runner", ShimDir: shimDir},
		RunningExecutable: runningBin,
		RunningVersion:    "1.5.3",
		ReadBinaryVersion: func(string) (string, error) { return "", errors.New("same binary should reuse the running version") },
	})
	if got.Severity != severityOK {
		t.Fatalf("binary_identity severity = %q, want OK; msg=%q", got.Severity, got.Message)
	}
	for _, want := range []string{"running=1.5.3", "dispatcher=1.5.3", "PATH=1.5.3"} {
		if !strings.Contains(got.Message, want) {
			t.Fatalf("binary_identity message missing %q: %q", want, got.Message)
		}
	}
}

func TestDispatcherBinaryTargetParsesGeneratedQuoting(t *testing.T) {
	shimDir := t.TempDir()
	want := filepath.Join(t.TempDir(), "agentchute's binary")
	mustWrite(t, filepath.Join(shimDir, "ac"), []byte(renderDispatcherScript(want, shimDir)))

	got, err := dispatcherBinaryTarget(doctorOptions{GlobalState: &setupGlobalState{ShimDir: shimDir}})
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("dispatcher target = %q, want %q", got, want)
	}
}

func TestMainVersionFromLDFlags(t *testing.T) {
	for flags, want := range map[string]string{
		`-s -w -X main.version=1.5.3`:  "1.5.3",
		`-s -X=main.version=v1.5.4`:    "v1.5.4",
		`-s -X other.value=irrelevant`: "",
	} {
		if got := mainVersionFromLDFlags(flags); got != want {
			t.Errorf("mainVersionFromLDFlags(%q) = %q, want %q", flags, got, want)
		}
	}
}

// hookWrapperForAgent and shimNamesForAgent must resolve explicitly named
// wrapper-prefixed ids to their canonical wrapper, not only exact base ids.
func TestWrapperResolutionHandlesExplicitPrefixedIDs(t *testing.T) {
	cases := []struct {
		id          string
		wantWrapper string
		hookable    bool
		wantShim    string
	}{
		{"codex", "codex", true, "ac-codex"},
		{"codex-review", "codex", true, "ac-codex"},
		{"claude-code-review", "claude-code", true, "ac-claude"},
		{"gemini-cli-review", "gemini-cli", true, "ac-gemini"},
		{"grok-review", "", false, "ac-grok"}, // hookless, but still shimmed
	}
	for _, tc := range cases {
		w, ok := hookWrapperForAgent(tc.id)
		if ok != tc.hookable || (ok && w != tc.wantWrapper) {
			t.Errorf("hookWrapperForAgent(%q) = (%q,%v), want (%q,%v)", tc.id, w, ok, tc.wantWrapper, tc.hookable)
		}
		if names := shimNamesForAgent(tc.id); len(names) != 1 || names[0] != tc.wantShim {
			t.Errorf("shimNamesForAgent(%q) = %v, want [%s]", tc.id, names, tc.wantShim)
		}
	}
}

// v2.5 plan B5: registration_freshness reads the registration's own
// last_seen directly (`.live` is deleted).
func TestDoctorWarnsOnStaleRegistration(t *testing.T) {
	cfg := newDoctorCfg(t)
	regPath := cfg.AgentRegistrationPath("claude-code")
	reg := &loop.Registration{
		AgentID:     "claude-code",
		Vendor:      "anthropic",
		ControlRepo: cfg.ControlRepo,
		LastSeen:    time.Now().UTC().Truncate(time.Second),
	}
	if err := loop.WriteRegistration(regPath, reg); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.AgentInboxDir("claude-code"), 0o700); err != nil {
		t.Fatal(err)
	}

	// Fresh registration => OK.
	r := runDoctorChecks(cfg, "claude-code", doctorOptions{Now: time.Now().UTC()})
	if got := findCheck(t, r, "registration_freshness"); got.Severity != severityOK {
		t.Errorf("fresh registration severity = %q, want OK; msg=%q", got.Severity, got.Message)
	}

	// Backdated registration => WARN (not BLOCKER; doctor diagnoses, gate enforces).
	backdateRegistration(t, cfg, "claude-code", time.Now().UTC().Add(-2*StaleRegThreshold))
	r = runDoctorChecks(cfg, "claude-code", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "registration_freshness")
	if got.Severity != severityWarn {
		t.Errorf("stale registration severity = %q, want WARN (not BLOCKER; doctor diagnoses, gate enforces)", got.Severity)
	}
}

func TestDoctorWarnsOnUnreadInboxNotBlocks(t *testing.T) {
	cfg := newDoctorCfg(t)
	mustWriteCanonicalHook(t, cfg.ControlRepo, "claude-code")
	stub := filepath.Join(cfg.ControlRepo, "stub-agentchute")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", stub)
	regPath := cfg.AgentRegistrationPath("claude-code")
	reg := &loop.Registration{
		AgentID:     "claude-code",
		Vendor:      "anthropic",
		ControlRepo: cfg.ControlRepo,
		LastSeen:    time.Now().UTC().Truncate(time.Second),
	}
	if err := loop.WriteRegistration(regPath, reg); err != nil {
		t.Fatal(err)
	}
	inbox := cfg.AgentInboxDir("claude-code")
	if err := os.MkdirAll(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	mustWriteTestInbox(t, inbox, "codex", 1,
		[]byte("---\nfrom: codex\nto: claude-code\ntask: x\n---\n\nb\n"))

	r := runDoctorChecks(cfg, "claude-code", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "inbox_state")
	if got.Severity != severityWarn {
		t.Errorf("inbox_state severity = %q, want WARN (doctor diagnoses; gate enforces blocking on unread)", got.Severity)
	}
	if r.Blockers != 0 {
		t.Errorf("Blockers = %d, want 0 (unread mail is informational in doctor)", r.Blockers)
	}
}

// v0.1.3 hotfix (codex review on d73d4dd): AGENTCHUTE_BIN must point at
// a regular, executable file. A directory at that path was previously
// accepted as "OK" because the check was just os.Stat — hooks would
// then fail to launch the binary because /tmp is not a binary.
func TestDoctorAGENTCHUTE_BINRejectsDirectory(t *testing.T) {
	cfg := newDoctorCfg(t)
	t.Setenv("AGENTCHUTE_BIN", cfg.ControlRepo) // a directory
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "binary_on_path")
	if got.Severity == severityOK {
		t.Errorf("binary_on_path severity = %q, want WARN/BLOCKER for directory at AGENTCHUTE_BIN", got.Severity)
	}
}

// Non-executable regular file at AGENTCHUTE_BIN must also be flagged —
// the hook would launch it via exec which requires the exec bit.
func TestDoctorAGENTCHUTE_BINRejectsNonExecutable(t *testing.T) {
	cfg := newDoctorCfg(t)
	notExec := filepath.Join(cfg.ControlRepo, "not-executable")
	if err := os.WriteFile(notExec, []byte("text"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", notExec)
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "binary_on_path")
	if got.Severity == severityOK {
		t.Errorf("binary_on_path severity = %q, want WARN/BLOCKER for non-executable file at AGENTCHUTE_BIN", got.Severity)
	}
}

// Sanity: a real executable file at AGENTCHUTE_BIN does pass.
func TestDoctorAGENTCHUTE_BINAcceptsExecutableFile(t *testing.T) {
	cfg := newDoctorCfg(t)
	exec := filepath.Join(cfg.ControlRepo, "executable-stub")
	if err := os.WriteFile(exec, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTCHUTE_BIN", exec)
	r := runDoctorChecks(cfg, "", doctorOptions{Now: time.Now().UTC()})
	got := findCheck(t, r, "binary_on_path")
	if got.Severity != severityOK {
		t.Errorf("binary_on_path severity = %q, want OK for valid executable", got.Severity)
	}
}

func TestCmdDoctorJSONShape(t *testing.T) {
	cfg := newDoctorCfg(t)
	t.Setenv("AGENTCHUTE_BIN", "")
	t.Setenv("PATH", t.TempDir())
	// cmdDoctor calls loop.Discover, which needs AGENTCHUTE.md at the
	// control repo root. newDoctorCfg only sets up the loop dir; add the
	// spec file so discovery succeeds.
	if err := os.WriteFile(filepath.Join(cfg.ControlRepo, "AGENTCHUTE.md"), []byte("# Spec"), 0o644); err != nil {
		t.Fatal(err)
	}
	withCwd(t, cfg.ControlRepo, func() {
		out, err := captureStdout(t, func() error { return cmdDoctor([]string{"--json"}) })
		if err != nil {
			t.Fatalf("cmdDoctor --json: %v", err)
		}
		var report doctorReport
		if jerr := json.Unmarshal([]byte(out), &report); jerr != nil {
			t.Fatalf("unmarshal doctor json: %v\n%s", jerr, out)
		}
		if len(report.Checks) == 0 {
			t.Error("checks empty in JSON output")
		}
	})
}

// Discovery failure → BLOCKER on `discover` + exit nonzero. Confirms
// doctor refuses to falsely declare a broken repo healthy.
func TestCmdDoctorDiscoveryFailureBlocks(t *testing.T) {
	t.Setenv("AGENTCHUTE_CONTROL_REPO", "")
	t.Setenv("AGENTCHUTE_LOOP_DIR", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	root := t.TempDir()
	// No AGENTCHUTE.md, no .agentchute/loop — discovery will fail.
	withCwd(t, root, func() {
		_, err := captureStdout(t, func() error { return cmdDoctor(nil) })
		if err == nil {
			t.Fatal("expected error for missing scaffold")
		}
		if !errors.Is(err, errBlocked) {
			t.Errorf("err = %v, want errBlocked (discovery failure should be a doctor blocker)", err)
		}
	})
}

// mustWriteGuardLatchAt writes a guard latch file directly with a specific
// SetAt (loop.SetGuardLatch always stamps time.Now(), so backdating for a
// staleness test needs a direct write).
func mustWriteGuardLatchAt(t *testing.T, cfg *loop.Config, id, session string, setAt time.Time) {
	t.Helper()
	body, err := json.Marshal(loop.GuardLatch{V: 1, Session: session, SetAt: setAt})
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, cfg.GuardLatchPath(id), body)
}

func TestDoctorGuardLatchAgeAbsent(t *testing.T) {
	cfg := newDoctorCfg(t)
	got := checkGuardLatchAge(cfg, "bob", time.Now().UTC())
	if got.Severity != severityOK {
		t.Errorf("guard_latch_age severity = %q, want OK when absent; msg=%q", got.Severity, got.Message)
	}
}

// TestDoctorGuardLatchAgeAbsentDoesNotCreateStateDir is codex review PR #89
// round 5: doctor is documented strictly read-only, but ReadGuardLatch takes
// WithAgentLock, which creates state/<id>/ and its lock file as a side
// effect — checkGuardLatchAge must use the non-mutating loop.PeekGuardLatch
// instead, so reporting "no guard latch" for an id with NO existing state
// dir must not manufacture one.
func TestDoctorGuardLatchAgeAbsentDoesNotCreateStateDir(t *testing.T) {
	cfg := newDoctorCfg(t)
	stateDir := cfg.AgentStateDir("bob")
	if _, err := os.Stat(stateDir); !os.IsNotExist(err) {
		t.Fatalf("precondition failed: state dir already exists: %v", err)
	}
	if got := checkGuardLatchAge(cfg, "bob", time.Now().UTC()); got.Severity != severityOK {
		t.Fatalf("guard_latch_age severity = %q, want OK", got.Severity)
	}
	if _, err := os.Stat(stateDir); !os.IsNotExist(err) {
		t.Fatalf("read-only doctor check created state dir: %v", err)
	}
}

func TestDoctorGuardLatchAgeFreshIsOK(t *testing.T) {
	cfg := newDoctorCfg(t)
	now := time.Now().UTC()
	mustWriteGuardLatchAt(t, cfg, "bob", "tok-1", now.Add(-1*time.Minute))
	got := checkGuardLatchAge(cfg, "bob", now)
	if got.Severity != severityOK {
		t.Errorf("guard_latch_age severity = %q, want OK for a 1m-old latch; msg=%q", got.Severity, got.Message)
	}
}

func TestDoctorGuardLatchAgeStaleWarns(t *testing.T) {
	cfg := newDoctorCfg(t)
	now := time.Now().UTC()
	mustWriteGuardLatchAt(t, cfg, "bob", "tok-1", now.Add(-45*time.Minute))
	got := checkGuardLatchAge(cfg, "bob", now)
	if got.Severity != severityWarn {
		t.Errorf("guard_latch_age severity = %q, want WARN for a 45m-old latch; msg=%q", got.Severity, got.Message)
	}
	for _, want := range []string{"repair that hook FIRST", "temporary unwedge", "turn-end"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("message missing %q: %q", want, got.Message)
		}
	}
}

func TestDoctorGuardLatchAgeCorruptFileWarns(t *testing.T) {
	cfg := newDoctorCfg(t)
	mustWrite(t, cfg.GuardLatchPath("bob"), []byte("{not valid json"))
	got := checkGuardLatchAge(cfg, "bob", time.Now().UTC())
	if got.Severity != severityWarn {
		t.Errorf("guard_latch_age severity = %q, want WARN for a corrupt file; msg=%q", got.Severity, got.Message)
	}
	if !strings.Contains(got.Message, "corrupt") {
		t.Errorf("message should say the latch is corrupt: %q", got.Message)
	}
}
